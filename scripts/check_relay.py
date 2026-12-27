"""Exercise the exact CloudFormation inline handler with AWS calls stubbed."""
import hmac
import os
from pathlib import Path
import sys
from textwrap import dedent
import time
from unittest.mock import MagicMock

resource = Path('deploy/service.yml').read_text().split('  Relay:\n', 1)[1]
code = dedent(resource.split('ZipFile: |\n', 1)[1].split('  SocketInvoke:', 1)[0])
os.environ.update(KEY='fixture', TABLE='fixture', ENDPOINT='https://example.test')
sys.modules['boto3'] = sys.modules['boto3.dynamodb.conditions'] = MagicMock()
scope = {}
exec(compile(code, "relay.py", "exec"), scope)
handler, table, gateway = (scope[k] for k in ("handler", "table", "gateway"))
now = int(time.time())


def connect(room, side, origin, deadline):
    raw = f"{room}.{deadline}.{now + 90}.{side}"
    ticket = raw + "." + hmac.digest(b'fixture', raw.encode(), 'sha256').hex()
    result = handler(dict(requestContext=dict(connectionId=side, routeKey='$connect'),
                          headers={'Origin': origin, 'Sec-WebSocket-Protocol': ticket}), None)
    if result['statusCode'] == 200:
        assert result['headers']['Sec-WebSocket-Protocol'] == ticket
    return result['statusCode']


customer = 'https://mothersden.fe3dr.com'
vendor = 'https://admin-mothersden.fe3dr.com'
assert connect("one", "customer", customer, now - 1) == 403
assert connect("one", "staff", customer, now + 30) == 403
assert connect("one", "customer", customer, now + 30) == 200
assert connect("one", "staff", vendor, now + 30) == 200
table.get_item.return_value = {'Item': dict(room='one', side='customer', expires=now + 60)}
table.query.return_value = {'Items': [dict(cid=k, side=k, expires=now + 60) for k in ['customer', 'staff']]}
event = dict(requestContext=dict(connectionId='customer', routeKey='$default'))
assert handler(dict(event, body='arbitrary payload'), None)['statusCode'] == 403
for frame in ['refresh', 'typing', 'typing-start', 'typing-stop']:
    assert handler(dict(event, body=frame), None)['statusCode'] == 200
    gateway.post_to_connection.assert_called_with(ConnectionId='staff', Data=frame.encode())
assert gateway.post_to_connection.call_count == 4
