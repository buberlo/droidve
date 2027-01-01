cd /usr/src/node-red
export NODE_PATH="$PWD/node_modules:$HOME/node_modules"
printf 'module.exports = { uiHost: "127.0.0.1", uiPort: %s, functionExternalModules: false, externalModules: { palette: {allowInstall: false} }, nodesExcludes: ["90-exec.js"] };\n' "$DVE_HTTP_PORT" >"$HOME/settings.js"
exec node node_modules/node-red/red.js --userDir "$HOME" --settings "$HOME/settings.js"
