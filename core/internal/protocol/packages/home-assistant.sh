export PYTHONPATH=/opt/ha-python
if [ ! -f configuration.yaml ]; then
cat >configuration.yaml <<CONFIG
frontend:
api:
input_boolean:
  droidve_test:
    name: Test light
CONFIG
fi
# Android may deny adapter enumeration even though the loopback HTTP
# listener works. Report no discoverable adapters in that case.
exec python3 -c '
import ifaddr
import runpy

enumerate_adapters = ifaddr.get_adapters

def available_adapters(*args, **kwargs):
    try:
        return enumerate_adapters(*args, **kwargs)
    except PermissionError:
        return []

ifaddr.get_adapters = available_adapters
runpy.run_module("homeassistant", run_name="__main__", alter_sys=True)
' --config "$HOME" --skip-pip
