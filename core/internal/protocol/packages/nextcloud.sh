export PHP_MEMORY_LIMIT=512M PHP_UPLOAD_LIMIT=512M APACHE_CONFDIR=/etc/apache2 APACHE_ENVVARS=/etc/apache2/envvars
printf "opcache.enable=0\nopcache.jit=disable\napc.enabled=1\n" >/usr/local/etc/php/conf.d/zz-droidve.ini
cd /usr/src/nextcloud
if [ ! -s config/config.php ]; then
    OC_PASS=$(cat "$HOME/.initial")
    export OC_PASS
    php -d memory_limit=512M -r '$_SERVER["argv"]=$argv=["occ","maintenance:install","--database=sqlite","--admin-user=admin","--admin-pass=".getenv("OC_PASS"),"--data-dir=".getenv("HOME")."/data"]; $_SERVER["argc"]=$argc=count($argv); require "occ";'
    unset OC_PASS
fi
php -r '$CONFIG=["trusted_domains"=>array_values(array_filter(["localhost","127.0.0.1",getenv("DVE_LAN_IP")])),"overwriteprotocol"=>"https"];file_put_contents("config/droidve.config.php","<?php\n\$CONFIG=".var_export($CONFIG,true).";\n");'
export APACHE_BODY_LIMIT=1073741824 APACHE_RUN_DIR="$HOME" APACHE_PID_FILE="$HOME/httpd.pid" APACHE_LOG_DIR="$HOME" APACHE_LOCK_DIR="$HOME" APACHE_RUN_USER=www-data APACHE_RUN_GROUP=www-data
sed -i "s|^Listen .*|Listen 127.0.0.1:$DVE_HTTP_PORT|" /etc/apache2/ports.conf
sed -i "s|/var/www/html|/usr/src/nextcloud|g;s|<VirtualHost .*|<VirtualHost 127.0.0.1:$DVE_HTTP_PORT>|" /etc/apache2/sites-available/000-default.conf
printf '<Directory /usr/src/nextcloud>\nAllowOverride All\nRequire all granted\n</Directory>\n' >/etc/apache2/conf-enabled/droidve.conf
exec apache2 -DFOREGROUND -C "ServerName localhost" -E /dev/stderr
