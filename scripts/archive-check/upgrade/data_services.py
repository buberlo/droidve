"""Authenticated native-protocol checks from the Mac over temporary ADB forwards."""
import threading
import time

def check(name, port, password, value, write):
    time.sleep(5)
    if name == 'postgresql':
        import pg8000
        db = pg8000.connect(host='127.0.0.1', port=port, user='postgres', password=password, timeout=10)
        try:
            cursor = db.cursor()
            if write:
                cursor.execute('CREATE TABLE proof (value TEXT NOT NULL)')
                cursor.execute('INSERT INTO proof VALUES (%s)', (value,))
                db.commit()
            cursor.execute('SELECT value FROM proof')
            assert [row[0] for row in cursor.fetchall()] == [value]
        finally:
            db.close()
    elif name == 'redis':
        import redis
        with redis.Redis(host='127.0.0.1', port=port, password=password, socket_timeout=8) as db:
            if write:
                assert db.set('proof', value)
            assert db.get('proof') == value.encode()
    elif name == 'mosquitto':
        import paho.mqtt.client as mqtt
        def client():
            c = mqtt.Client(mqtt.CallbackAPIVersion.VERSION2)
            c.username_pw_set('admin', password)
            c.connect('127.0.0.1', port)
            return c
        if write:
            publisher = client()
            publisher.loop_start()
            try:
                result = publisher.publish('fixture/proof', value, qos=1, retain=True)
                result.wait_for_publish(10)
                assert result.is_published()
            finally:
                publisher.disconnect()
                publisher.loop_stop()
        subscriber = client()
        received = threading.Event()
        def message(c, userdata, msg):
            if msg.topic == 'fixture/proof' and msg.retain and msg.payload == value.encode():
                received.set()
        subscriber.on_message = message
        subscriber.on_connect = lambda c, *args: c.subscribe('fixture/proof', 1)
        subscriber.loop_start()
        try:
            assert received.wait(10), 'missing retained MQTT publication'
        finally:
            subscriber.disconnect()
            subscriber.loop_stop()
    else:
        raise ValueError(name)
