"""Run on an integrated APK on its build host. Mutations stay in memory."""
import sys
from zipfile import ZipFile
from check_release import payload_issues, vm_issues


class Variant:
    def __init__(self, base, entry, replacement):
        self.base, self.entry, self.replacement = base, entry, replacement

    def namelist(self):
        return [n for n in self.base.namelist() if n != self.entry or self.replacement is not None]

    def getinfo(self, name):
        return self.base.getinfo(name)

    def read(self, name):
        if name != self.entry:
            return self.base.read(name)
        if self.replacement is None:
            raise KeyError(name)
        return self.replacement


if __name__ == '__main__':
    with ZipFile(sys.argv[1]) as apk:
        errors = payload_issues(apk)
        if errors:
            raise SystemExit(errors)
        print('PASS integrated payload')
        if 'assets/qemu/links' in apk.namelist():
            notice = next(n for n in apk.namelist() if n.startswith('assets/licenses/vm/') and n.endswith('.txt'))
            for entry,replacement,reason in [
                ('assets/licenses/vm/components.json', b'{}', 'VM inventory'),
                ('assets/qemu/links', b'changed', 'VM digest mismatch'),
                ('lib/arm64-v8a/libvm_qemu-system-aarch64.so', None, 'VM file set'),
                (notice, None, 'VM notice'),
                (notice, b'wrong', 'VM notice'),
            ]:
                if not any(issue.startswith(reason) for issue in vm_issues(Variant(apk,entry,replacement))):
                    raise SystemExit('Missed VM mutation at '+entry)
                print('PASS rejected VM mutation at',entry)
        for entry, replacement, reason in [
            ('assets/licenses/core/components.json', b'{}', 'Core notice mismatch'),
            ('assets/licenses/core/NOTICES.txt', b'partial', 'Core notice mismatch'),
            ('assets/licenses/uml/sources.json', b'{}', 'Incomplete UML provenance'),
            ('lib/arm64-v8a/libdveuml_kernel.so', b'changed', 'UML digest mismatch'),
            ('lib/arm64-v8a/libdveuml_stub.so', None, 'Incomplete UML provenance'),
            ('assets/licenses/apple/LICENSE', None, 'Missing or empty'),
            ('assets/licenses/windows/ADDITIONAL-TERMS.md', None, 'Missing or empty'),
        ]:
            issues = payload_issues(Variant(apk, entry, replacement))
            if not any(issue.startswith(reason) for issue in issues):
                raise SystemExit('Missed payload mutation at ' + entry)
            print('PASS rejected mutation at', entry)
