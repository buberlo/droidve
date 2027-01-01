# Store only the ACL hash in the server configuration.
digest=$(sha256sum .initial | cut -d' ' -f1)
printf 'user default on #%s ~* &* +@all -@dangerous +info +client|setname +client|setinfo +client|list\n' "$digest" > users.acl
exec redis-server --bind 127.0.0.1 --port "$DVE_HTTP_PORT" --aclfile "$HOME/users.acl" --dir "$HOME" --appendonly yes --save "" --maxmemory 128mb --maxmemory-policy noeviction
