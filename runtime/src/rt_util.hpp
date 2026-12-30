#pragma once

#include <stddef.h>
#include <stdint.h>

#include "arch.hpp"

namespace plx {

inline size_t rt_strlen(const char* s) {
    size_t n = 0;
    while (s && s[n]) ++n;
    return n;
}

inline void* rt_memcpy(void* dst, const void* src, size_t n) {
    auto* d = static_cast<uint8_t*>(dst);
    const auto* s = static_cast<const uint8_t*>(src);
    for (size_t i = 0; i < n; ++i) d[i] = s[i];
    return dst;
}

inline void* rt_memmove(void* dst, const void* src, size_t n) {
    auto* d = static_cast<uint8_t*>(dst);
    const auto* s = static_cast<const uint8_t*>(src);
    if (d < s) {
        for (size_t i = 0; i < n; ++i) d[i] = s[i];
    } else if (d > s) {
        for (size_t i = n; i > 0; --i) d[i - 1] = s[i - 1];
    }
    return dst;
}

inline void* rt_memset(void* dst, int c, size_t n) {
    auto* d = static_cast<uint8_t*>(dst);
    for (size_t i = 0; i < n; ++i) d[i] = static_cast<uint8_t>(c);
    return dst;
}

inline int rt_strcmp(const char* a, const char* b) {
    while (*a && *a == *b) {
        ++a;
        ++b;
    }
    return static_cast<unsigned char>(*a) - static_cast<unsigned char>(*b);
}

inline int rt_strncmp(const char* a, const char* b, size_t n) {
    for (size_t i = 0; i < n; ++i) {
        if (a[i] != b[i] || a[i] == '\0') return static_cast<unsigned char>(a[i]) - static_cast<unsigned char>(b[i]);
    }
    return 0;
}

inline const char* rt_strchr(const char* s, char ch) {
    while (*s) {
        if (*s == ch) return s;
        ++s;
    }
    return ch == '\0' ? s : nullptr;
}

inline const char* rt_strrchr(const char* s, char ch) {
    const char* last = nullptr;
    while (*s) {
        if (*s == ch) last = s;
        ++s;
    }
    return ch == '\0' ? s : last;
}

inline bool rt_str_copy(char* dst, size_t cap, const char* src) {
    if (!cap) return false;
    size_t i = 0;
    while (src && src[i] && i + 1 < cap) {
        dst[i] = src[i];
        ++i;
    }
    dst[i] = '\0';
    return !src || src[i] == '\0';
}

inline bool rt_str_append(char* dst, size_t cap, const char* src) {
    size_t cur = rt_strlen(dst);
    if (cur >= cap) return false;
    return rt_str_copy(dst + cur, cap - cur, src);
}

inline size_t rt_u64_to_dec(uint64_t v, char* out, size_t cap) {
    char tmp[24];
    size_t len = 0;
    if (v == 0) {
        tmp[len++] = '0';
    } else {
        while (v > 0 && len < sizeof(tmp)) {
            tmp[len++] = static_cast<char>('0' + (v % 10));
            v /= 10;
        }
    }
    if (len + 1 > cap) return 0;
    for (size_t i = 0; i < len; ++i) out[i] = tmp[len - 1 - i];
    out[len] = '\0';
    return len;
}

inline size_t rt_i64_to_dec(int64_t v, char* out, size_t cap) {
    if (v < 0) {
        if (cap < 2) return 0;
        out[0] = '-';
        return 1 + rt_u64_to_dec(static_cast<uint64_t>(-(v + 1)) + 1, out + 1, cap - 1);
    }
    return rt_u64_to_dec(static_cast<uint64_t>(v), out, cap);
}

inline size_t rt_u64_to_hex(uint64_t v, char* out, size_t cap) {
    static constexpr char kHex[] = "0123456789abcdef";
    char tmp[20];
    size_t len = 0;
    if (v == 0) {
        tmp[len++] = '0';
    } else {
        while (v > 0 && len < sizeof(tmp)) {
            tmp[len++] = kHex[v & 0xF];
            v >>= 4;
        }
    }
    if (len + 1 > cap) return 0;
    for (size_t i = 0; i < len; ++i) out[i] = tmp[len - 1 - i];
    out[len] = '\0';
    return len;
}

inline bool rt_dec_to_u64(const char* s, uint64_t& out) {
    if (!s || *s < '0' || *s > '9') return false;
    uint64_t v = 0;
    while (*s >= '0' && *s <= '9') {
        v = v * 10 + static_cast<uint64_t>(*s - '0');
        ++s;
    }
    out = v;
    return true;
}

inline bool rt_hex_to_u64(const char* s, uint64_t& out, const char** end = nullptr) {
    uint64_t v = 0;
    size_t n = 0;
    while (*s) {
        uint64_t d;
        if (*s >= '0' && *s <= '9') d = static_cast<uint64_t>(*s - '0');
        else if (*s >= 'a' && *s <= 'f') d = static_cast<uint64_t>(*s - 'a' + 10);
        else if (*s >= 'A' && *s <= 'F') d = static_cast<uint64_t>(*s - 'A' + 10);
        else break;
        v = (v << 4) | d;
        ++s;
        ++n;
    }
    if (!n) return false;
    out = v;
    if (end) *end = s;
    return true;
}

inline void rt_write_all(int fd, const char* data, size_t len) {
    size_t off = 0;
    while (off < len) {
        long r = raw_syscall3(__NR_write, fd, reinterpret_cast<long>(data + off), static_cast<long>(len - off));
        if (r <= 0) break;
        off += static_cast<size_t>(r);
    }
}

inline void rt_write_str(int fd, const char* s) {
    if (fd >= 0 && s) rt_write_all(fd, s, rt_strlen(s));
}

inline void rt_log_line(int fd, const char* prefix, const char* a = nullptr, const char* b = nullptr, const char* c = nullptr) {
    if (fd < 0) return;
    char buf[512];
    buf[0] = '\0';
    rt_str_append(buf, sizeof(buf), prefix);
    if (a) rt_str_append(buf, sizeof(buf), a);
    if (b) rt_str_append(buf, sizeof(buf), b);
    if (c) rt_str_append(buf, sizeof(buf), c);
    rt_str_append(buf, sizeof(buf), "\n");
    rt_write_all(fd, buf, rt_strlen(buf));
}

inline uint64_t rt_align_down(uint64_t v, uint64_t a) { return v & ~(a - 1); }
inline uint64_t rt_align_up(uint64_t v, uint64_t a) { return (v + a - 1) & ~(a - 1); }

}  // namespace plx
