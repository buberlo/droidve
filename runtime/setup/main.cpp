// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/xattr.h>
#include <unistd.h>
#include <zlib.h>

#include <algorithm>
#include <string>
#include <vector>

#include "sha256.hpp"
#include "third_party/zstd.h"

namespace {

constexpr uint32_t kPlxStatMagic = 0x504C5853u;  // "PLXS"
constexpr const char* kPlxStatXattr = "user.plx.stat";

struct PlxStatXattr {
    uint32_t magic;
    uint32_t uid;
    uint32_t gid;
    uint32_t mode;
};

void write_xattr(const std::string& path, uint32_t uid, uint32_t gid, uint32_t full_mode, bool is_symlink) {
    PlxStatXattr xa{kPlxStatMagic, uid, gid, full_mode};
    int rc = is_symlink
        ? lsetxattr(path.c_str(), kPlxStatXattr, &xa, sizeof(xa), 0)
        : setxattr(path.c_str(), kPlxStatXattr, &xa, sizeof(xa), 0);
    if (rc != 0 && errno != ENOTSUP && errno != EOPNOTSUPP) {
        // Non-fatal on filesystems that restrict user.* xattrs.
    }
}

// Android app storage may reject link(2). Preserve the contents and guest
// metadata of regular files without following symlinks in the link source.
bool copy_hardlink(const std::string& dest, const std::string& rel, const std::string& target) {
    int in = open(dest.c_str(), O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    for (size_t pos = 0; in >= 0;) {
        size_t end = rel.find('/', pos);
        int next = openat(in, rel.substr(pos, end - pos).c_str(),
                          O_RDONLY | O_NOFOLLOW | O_NONBLOCK | O_CLOEXEC);
        close(in);
        in = next;
        if (end == std::string::npos) break;
        pos = end + 1;
    }
    if (in < 0) return false;
    struct stat st{};
    bool ok = fstat(in, &st) == 0 && S_ISREG(st.st_mode);
    int out = ok ? open(target.c_str(), O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0600) : -1;
    ok = out >= 0;
    char buf[32768];
    while (ok) {
        ssize_t n = read(in, buf, sizeof(buf));
        if (n == 0) break;
        if (n < 0) { ok = false; break; }
        for (ssize_t off = 0; off < n;) {
            ssize_t w = write(out, buf + off, n - off);
            if (w <= 0) { ok = false; break; }
            off += w;
        }
    }
    if (ok) ok = fchmod(out, st.st_mode & 0777) == 0;
    PlxStatXattr xa{};
    if (ok && fgetxattr(in, kPlxStatXattr, &xa, sizeof(xa)) == sizeof(xa))
        ok = fsetxattr(out, kPlxStatXattr, &xa, sizeof(xa), 0) == 0;
    close(in);
    if (out >= 0 && close(out) != 0) ok = false;
    return ok;
}

void mkdir_p(const std::string& path, mode_t mode) {
    std::string cur;
    for (size_t i = 0; i < path.size(); ++i) {
        cur.push_back(path[i]);
        if (path[i] == '/' || i + 1 == path.size()) {
            if (!cur.empty() && cur != "/") {
                mkdir(cur.c_str(), mode);
            }
        }
    }
}

void ensure_parent_dir(const std::string& path) {
    size_t slash = path.rfind('/');
    if (slash != std::string::npos && slash > 0) {
        mkdir_p(path.substr(0, slash), 0755);
    }
}

bool sanitize_rel_path(const std::string& raw, std::string& out) {
    size_t start = 0;
    while (start < raw.size() && raw[start] == '/') ++start;
    while (raw.compare(start, 2, "./") == 0) {
        start += 2;
        while (start < raw.size() && raw[start] == '/') ++start;
    }
    std::string s = raw.substr(start);
    while (!s.empty() && s.back() == '/') s.pop_back();
    if (s.empty() || s == ".") {
        out.clear();
        return true;
    }
    // Reject any ".." path component.
    size_t pos = 0;
    while (pos <= s.size()) {
        size_t slash = s.find('/', pos);
        std::string comp = (slash == std::string::npos) ? s.substr(pos) : s.substr(pos, slash - pos);
        if (comp == "..") return false;
        if (slash == std::string::npos) break;
        pos = slash + 1;
    }
    out = s;
    return true;
}

// Guest links can be absolute. Never follow one as a host directory while
// unpacking subsequent entries, even if the entry itself looks relative.
bool safe_parents(const std::string& dest, const std::string& rel, bool include_leaf) {
    size_t pos = 0;
    for (;;) {
        pos = rel.find('/', pos);
        if (pos == std::string::npos && !include_leaf) return true;
        std::string path = dest + "/" + rel.substr(0, pos);
        struct stat st{};
        if (lstat(path.c_str(), &st) < 0) return errno == ENOENT;
        if (!S_ISDIR(st.st_mode)) return false;
        if (pos == std::string::npos) return true;
        ++pos;
    }
}

uint64_t parse_octal(const char* s, size_t n) {
    uint64_t v = 0;
    size_t i = 0;
    while (i < n && (s[i] == ' ' || s[i] == '\0')) ++i;
    for (; i < n && s[i] >= '0' && s[i] <= '7'; ++i) {
        v = (v << 3) | static_cast<uint64_t>(s[i] - '0');
    }
    return v;
}

void parse_pax(const std::string& data,
               std::string& path,
               std::string& linkpath,
               bool& has_uid, uint32_t& uid,
               bool& has_gid, uint32_t& gid,
               bool& has_size, uint64_t& size) {
    size_t pos = 0;
    while (pos < data.size()) {
        size_t sp = data.find(' ', pos);
        if (sp == std::string::npos) break;
        size_t rec_len = static_cast<size_t>(strtoull(data.substr(pos, sp - pos).c_str(), nullptr, 10));
        if (rec_len == 0 || pos + rec_len > data.size()) break;
        std::string kv = data.substr(sp + 1, (pos + rec_len) - (sp + 1));
        if (!kv.empty() && kv.back() == '\n') kv.pop_back();
        size_t eq = kv.find('=');
        if (eq != std::string::npos) {
            std::string key = kv.substr(0, eq);
            std::string val = kv.substr(eq + 1);
            if (key == "path") path = val;
            else if (key == "linkpath") linkpath = val;
            else if (key == "uid") { has_uid = true; uid = static_cast<uint32_t>(strtoul(val.c_str(), nullptr, 10)); }
            else if (key == "gid") { has_gid = true; gid = static_cast<uint32_t>(strtoul(val.c_str(), nullptr, 10)); }
            else if (key == "size") { has_size = true; size = strtoull(val.c_str(), nullptr, 10); }
        }
        pos += rec_len;
    }
}

enum class Format { Raw, Gzip, Zstd };

class StreamReader {
public:
    explicit StreamReader(FILE* fp) : fp_(fp) {}
    ~StreamReader() {
        if (zctx_) ZSTD_freeDCtx(zctx_);
        if (gz_init_) inflateEnd(&zs_);
    }

    bool init() {
        uint8_t magic[4] = {};
        size_t got = fread(magic, 1, 4, fp_);
        if (got == 0) return false;
        sha_.update(magic, got);
        raw_bytes_ += got;
        raw_buf_.assign(magic, magic + got);
        raw_pos_ = 0;

        if (got >= 4 && magic[0] == 0x28 && magic[1] == 0xB5 && magic[2] == 0x2F && magic[3] == 0xFD) {
            fmt_ = Format::Zstd;
            zctx_ = ZSTD_createDCtx();
            if (!zctx_) return false;
        } else if (got >= 2 && magic[0] == 0x1F && magic[1] == 0x8B) {
            fmt_ = Format::Gzip;
            memset(&zs_, 0, sizeof(zs_));
            if (inflateInit2(&zs_, 16 + MAX_WBITS) != Z_OK) return false;
            gz_init_ = true;
        } else {
            fmt_ = Format::Raw;
        }
        return true;
    }

    // Reads up to n decompressed bytes; returns 0 on clean EOF, -1 on error.
    ssize_t read(uint8_t* dst, size_t n) {
        if (n == 0) return 0;
        size_t total = 0;
        while (total < n) {
            if (raw_pos_ >= raw_buf_.size() && !eof_) {
                if (!refill_raw()) return -1;
            }
            if (fmt_ == Format::Raw) {
                if (raw_pos_ >= raw_buf_.size()) break;
                size_t take = std::min(n - total, raw_buf_.size() - raw_pos_);
                memcpy(dst + total, raw_buf_.data() + raw_pos_, take);
                raw_pos_ += take;
                total += take;
            } else if (fmt_ == Format::Zstd) {
                if (raw_pos_ >= raw_buf_.size() && eof_) break;
                ZSTD_inBuffer zin{raw_buf_.data() + raw_pos_, raw_buf_.size() - raw_pos_, 0};
                ZSTD_outBuffer zout{dst + total, n - total, 0};
                size_t rc = ZSTD_decompressStream(zctx_, &zout, &zin);
                if (ZSTD_isError(rc)) {
                    fprintf(stderr, "[droidve-extract] zstd error: %s\n", ZSTD_getErrorName(rc));
                    return -1;
                }
                raw_pos_ += zin.pos;
                total += zout.pos;
                if (rc == 0 && raw_pos_ >= raw_buf_.size() && eof_) break;
                if (zout.pos == 0 && zin.pos == 0 && eof_) break;
            } else {  // Gzip
                if (gz_done_) break;
                zs_.next_in = raw_buf_.data() + raw_pos_;
                zs_.avail_in = static_cast<uInt>(raw_buf_.size() - raw_pos_);
                zs_.next_out = dst + total;
                zs_.avail_out = static_cast<uInt>(n - total);
                int rc = inflate(&zs_, Z_NO_FLUSH);
                size_t consumed = (raw_buf_.size() - raw_pos_) - zs_.avail_in;
                size_t produced = (n - total) - zs_.avail_out;
                raw_pos_ += consumed;
                total += produced;
                if (rc == Z_STREAM_END) {
                    gz_done_ = true;
                    break;
                }
                if (rc != Z_OK && rc != Z_BUF_ERROR) {
                    fprintf(stderr, "[droidve-extract] gzip error: %d\n", rc);
                    return -1;
                }
                if (consumed == 0 && produced == 0) {
                    fprintf(stderr, "[droidve-extract] incomplete gzip stream\n");
                    return -1;
                }
            }
        }
        return static_cast<ssize_t>(total);
    }

    // Drain remaining compressed input so SHA-256 covers the entire raw file/stream.
    bool finish() {
        uint8_t tmp[65536];
        // Tar ends before gzip padding and the CRC/size trailer.
        while (fmt_ == Format::Gzip && !gz_done_) {
            if (read(tmp, sizeof(tmp)) < 0) return false;
        }
        while (!eof_) {
            size_t got = fread(tmp, 1, sizeof(tmp), fp_);
            if (got == 0) break;
            sha_.update(tmp, got);
            raw_bytes_ += got;
        }
        return !ferror(fp_);
    }

    std::string sha256_hex() { return sha_.final_hex(); }
    uint64_t raw_bytes() const { return raw_bytes_; }

private:
    bool refill_raw() {
        raw_buf_.resize(65536);
        size_t got = fread(raw_buf_.data(), 1, raw_buf_.size(), fp_);
        if (got == 0) {
            if (ferror(fp_)) return false;
            eof_ = true;
            raw_buf_.clear();
            raw_pos_ = 0;
            return true;
        }
        sha_.update(raw_buf_.data(), got);
        raw_bytes_ += got;
        raw_buf_.resize(got);
        raw_pos_ = 0;
        return true;
    }

    FILE* fp_ = nullptr;
    Format fmt_ = Format::Raw;
    plx_setup::Sha256 sha_;
    std::vector<uint8_t> raw_buf_;
    size_t raw_pos_ = 0;
    uint64_t raw_bytes_ = 0;
    bool eof_ = false;
    ZSTD_DCtx* zctx_ = nullptr;
    z_stream zs_{};
    bool gz_init_ = false;
    bool gz_done_ = false;
};

bool read_exact(StreamReader& r, uint8_t* dst, size_t n) {
    size_t off = 0;
    while (off < n) {
        ssize_t got = r.read(dst + off, n - off);
        if (got <= 0) return false;
        off += static_cast<size_t>(got);
    }
    return true;
}

bool skip_exact(StreamReader& r, uint64_t n) {
    uint8_t tmp[32768];
    while (n > 0) {
        size_t take = static_cast<size_t>(std::min<uint64_t>(n, sizeof(tmp)));
        if (!read_exact(r, tmp, take)) return false;
        n -= take;
    }
    return true;
}

void usage() {
    fprintf(stderr, "Usage: droidve-extract --extract <path|-> --dest <dir> [--sha256 <hex64>]\n");
}

}  // namespace

int main(int argc, char** argv) {
    std::string archive;
    std::string dest;
    std::string expected_sha;

    for (int i = 1; i < argc; ++i) {
        std::string a = argv[i];
        if (a == "--extract" && i + 1 < argc) archive = argv[++i];
        else if (a == "--dest" && i + 1 < argc) dest = argv[++i];
        else if (a == "--sha256" && i + 1 < argc) expected_sha = argv[++i];
        else if (a == "--help" || a == "-h") { usage(); return 0; }
    }
    if (archive.empty() || dest.empty()) {
        usage();
        return 1;
    }
    while (dest.size() > 1 && dest.back() == '/') dest.pop_back();
    mkdir_p(dest, 0755);

    FILE* fp = (archive == "-") ? stdin : fopen(archive.c_str(), "rb");
    if (!fp) {
        fprintf(stderr, "[droidve-extract] failed to open '%s': %s\n", archive.c_str(), strerror(errno));
        return 1;
    }

    StreamReader reader(fp);
    if (!reader.init()) {
        fprintf(stderr, "[droidve-extract] empty or unreadable archive\n");
        if (fp != stdin) fclose(fp);
        return 1;
    }

    std::string gnu_long_name, gnu_long_link;
    std::string pax_path, pax_link;
    bool pax_has_uid = false, pax_has_gid = false, pax_has_size = false;
    uint32_t pax_uid = 0, pax_gid = 0;
    uint64_t pax_size = 0;

    uint64_t entries = 0;
    uint8_t hdr[512];
    uint8_t copy_buf[65536];

    for (;;) {
        ssize_t got = reader.read(hdr, 512);
        if (got == 0) break;
        if (got < 0) {
            if (fp != stdin) fclose(fp);
            return 1;
        }
        if (got < 512) {
            fprintf(stderr, "[droidve-extract] incomplete tar header\n");
            return 1;
        }
        bool all_zero = true;
        for (size_t i = 0; i < 512; ++i) {
            if (hdr[i] != 0) { all_zero = false; break; }
        }
        if (all_zero) break;

        char typeflag = static_cast<char>(hdr[156]);
        uint64_t size = parse_octal(reinterpret_cast<const char*>(hdr + 124), 12);
        uint32_t mode = static_cast<uint32_t>(parse_octal(reinterpret_cast<const char*>(hdr + 100), 8));
        uint32_t uid = static_cast<uint32_t>(parse_octal(reinterpret_cast<const char*>(hdr + 108), 8));
        uint32_t gid = static_cast<uint32_t>(parse_octal(reinterpret_cast<const char*>(hdr + 116), 8));
        uint64_t pad = (512 - (size % 512)) % 512;

        if (typeflag == 'L' || typeflag == 'K' || typeflag == 'x' || typeflag == 'g') {
            std::string meta;
            meta.resize(static_cast<size_t>(size));
            if (size > 0 && !read_exact(reader, reinterpret_cast<uint8_t*>(meta.data()), static_cast<size_t>(size))) {
                fprintf(stderr, "[droidve-extract] truncated tar metadata\n");
                if (fp != stdin) fclose(fp);
                return 1;
            }
            if (pad > 0 && !skip_exact(reader, pad)) return 1;
            if (!meta.empty() && meta.back() == '\0' && (typeflag == 'L' || typeflag == 'K')) {
                meta.pop_back();
            }
            if (typeflag == 'L') gnu_long_name = meta;
            else if (typeflag == 'K') gnu_long_link = meta;
            else if (typeflag == 'x') {
                parse_pax(meta, pax_path, pax_link, pax_has_uid, pax_uid, pax_has_gid, pax_gid, pax_has_size, pax_size);
            }
            continue;
        }

        // Resolve name and linkname with PAX > GNU > ustar precedence.
        std::string name;
        if (!pax_path.empty()) name = pax_path;
        else if (!gnu_long_name.empty()) name = gnu_long_name;
        else {
            std::string base(reinterpret_cast<const char*>(hdr), strnlen(reinterpret_cast<const char*>(hdr), 100));
            std::string prefix(reinterpret_cast<const char*>(hdr + 345), strnlen(reinterpret_cast<const char*>(hdr + 345), 155));
            name = prefix.empty() ? base : (prefix + "/" + base);
        }
        std::string linkname;
        if (!pax_link.empty()) linkname = pax_link;
        else if (!gnu_long_link.empty()) linkname = gnu_long_link;
        else {
            linkname.assign(reinterpret_cast<const char*>(hdr + 157), strnlen(reinterpret_cast<const char*>(hdr + 157), 100));
        }
        if (pax_has_uid) uid = pax_uid;
        if (pax_has_gid) gid = pax_gid;
        if (pax_has_size) {
            size = pax_size;
            pad = (512 - (size % 512)) % 512;
        }

        gnu_long_name.clear();
        gnu_long_link.clear();
        pax_path.clear();
        pax_link.clear();
        pax_has_uid = pax_has_gid = pax_has_size = false;

        std::string rel;
        if (!sanitize_rel_path(name, rel) || !safe_parents(dest, rel, typeflag == '5')) {
            fprintf(stderr, "[droidve-extract] rejecting unsafe path: %s\n", name.c_str());
            return 1;
        }
        if (rel.empty()) {
            if (!skip_exact(reader, size + pad)) return 1;
            continue;
        }
        std::string target = dest + "/" + rel;

        if (typeflag == '5') {
            mkdir_p(target, (mode & 0777u) | 0700u);
            if (chmod(target.c_str(), (mode & 01777u) | 0700u) != 0) {
                perror(target.c_str());
                return 1;
            }
            write_xattr(target, uid, gid, S_IFDIR | (mode & 07777u), false);
            if (!skip_exact(reader, size + pad)) return 1;
        } else if (typeflag == '0' || typeflag == '\0') {
            ensure_parent_dir(target);
            unlink(target.c_str());
            mode_t host_mode = (mode & 0777u) | 0600u;
            int out_fd = open(target.c_str(), O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, host_mode);
            if (out_fd < 0) {
                fprintf(stderr, "[droidve-extract] open(%s) failed: %s\n", target.c_str(), strerror(errno));
                return 1;
            } else {
                uint64_t left = size;
                bool ok = true;
                while (left > 0) {
                    size_t take = static_cast<size_t>(std::min<uint64_t>(left, sizeof(copy_buf)));
                    if (!read_exact(reader, copy_buf, take)) { ok = false; break; }
                    size_t woff = 0;
                    while (woff < take) {
                        ssize_t nw = write(out_fd, copy_buf + woff, take - woff);
                        if (nw <= 0) { ok = false; break; }
                        woff += static_cast<size_t>(nw);
                    }
                    if (!ok) break;
                    left -= take;
                }
                if (close(out_fd) != 0 || chmod(target.c_str(), host_mode) != 0) ok = false;
                write_xattr(target, uid, gid, S_IFREG | (mode & 07777u), false);
                if (!ok) {
                    fprintf(stderr, "[droidve-extract] write failed on %s\n", target.c_str());
                    if (fp != stdin) fclose(fp);
                    return 1;
                }
                if (pad > 0 && !skip_exact(reader, pad)) return 1;
            }
        } else if (typeflag == '2') {
            ensure_parent_dir(target);
            unlink(target.c_str());
            if (symlink(linkname.c_str(), target.c_str()) != 0) {
                perror(target.c_str());
                return 1;
            }
            write_xattr(target, uid, gid, S_IFLNK | 0777u, true);
            if (!skip_exact(reader, size + pad)) return 1;
        } else if (typeflag == '1') {
            std::string lrel;
            if (!sanitize_rel_path(linkname, lrel) || lrel.empty() || !safe_parents(dest, lrel, false)) {
                fprintf(stderr, "[droidve-extract] rejecting unsafe hardlink: %s\n", linkname.c_str());
                return 1;
            } else {
                ensure_parent_dir(target);
                unlink(target.c_str());
                std::string ltarget = dest + "/" + lrel;
                if (link(ltarget.c_str(), target.c_str()) != 0 &&
                    !((errno == EACCES || errno == EPERM || errno == EOPNOTSUPP) &&
                      copy_hardlink(dest, lrel, target))) {
                    perror(target.c_str());
                    return 1;
                }
            }
            if (!skip_exact(reader, size + pad)) return 1;
        } else if (typeflag == '6') {
            ensure_parent_dir(target);
            unlink(target.c_str());
            mkfifo(target.c_str(), (mode & 0777u) | 0600u);
            write_xattr(target, uid, gid, S_IFIFO | (mode & 07777u), false);
            if (!skip_exact(reader, size + pad)) return 1;
        } else if (typeflag == '3' || typeflag == '4') {
            // Android untrusted_app cannot mknod char/block devices; store stub with user.plx.stat.
            ensure_parent_dir(target);
            unlink(target.c_str());
            int sfd = open(target.c_str(), O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0600);
            if (sfd >= 0) close(sfd);
            uint32_t ftype = (typeflag == '3') ? S_IFCHR : S_IFBLK;
            write_xattr(target, uid, gid, ftype | (mode & 07777u), false);
            if (!skip_exact(reader, size + pad)) return 1;
        } else {
            if (!skip_exact(reader, size + pad)) return 1;
        }

        ++entries;
        if ((entries % 256) == 0) {
            printf("PROGRESS %llu %llu\n",
                   static_cast<unsigned long long>(reader.raw_bytes()),
                   static_cast<unsigned long long>(entries));
            fflush(stdout);
        }
    }

    if (!reader.finish()) return 1;
    if (fp != stdin) fclose(fp);

    std::string actual_sha = reader.sha256_hex();
    if (!expected_sha.empty()) {
        std::string exp_low = expected_sha;
        std::transform(exp_low.begin(), exp_low.end(), exp_low.begin(), ::tolower);
        if (actual_sha != exp_low) {
            fprintf(stderr, "[droidve-extract] SHA-256 mismatch: expected %s, got %s\n",
                    exp_low.c_str(), actual_sha.c_str());
            return 2;
        }
    }

    printf("SHA256 %s\nDONE %llu\n", actual_sha.c_str(), static_cast<unsigned long long>(entries));
    fflush(stdout);
    return 0;
}
