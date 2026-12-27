"""Exercise the deployed worker module using disposable service doubles."""
import json
import os
import sys
import time
from unittest.mock import MagicMock

sys.path.insert(0, "deploy")
sys.modules["boto3"] = sys.modules["boto3.dynamodb.conditions"] = MagicMock()
sys.modules["botocore.config"] = MagicMock()
os.environ.update(TABLE="fixture", RECEIPTS="fixture", ENDPOINT="https://example.test")
import delivery as worker

data = dict(kind="email", event="placed", order="abc12345", recipient="fixture@example.test",
            method="cod", carried=250, invoiced=False,
            days=[dict(date="2026-12-29", delivery=350, total=3150, fee=0, received=False,
                       items=[dict(name="<Lunch>", qty=2, unit=1400)], rewards=[])])
entry = {"body": json.dumps(data), "attributes": {"MessageDeduplicationId": "order-1"}}
event = {"Records": [entry]}
worker.ses.send_email.return_value = {"MessageId": "fixture"}
worker.receipts.get_item.return_value = {}
worker.handler(event, None)
mail = worker.ses.send_email.call_args.kwargs
assert mail["Destination"] == {"ToAddresses": ["fixture@example.test"]}
assert mail["FromEmailAddress"] == "Mother's Den <orders@fe3dr.com>"
simple = mail["Content"]["Simple"]
assert "received" in simple["Subject"]["Data"]
assert "&lt;Lunch&gt;" in simple["Body"]["Html"]["Data"]
assert "$34.00" in simple["Body"]["Text"]["Data"]
worker.receipts.get_item.return_value = {"Item": {"state": "sent"}}
worker.handler(event, None)
assert worker.ses.send_email.call_count == 1
for status in ("accepted", "updated", "out_for_delivery", "delivered", "cancelled"):
    data.update(event=status, invoiced=status == "delivered")
    text = worker.content(data)["Body"]["Text"]["Data"]
    assert ("invoice" in text.lower()) == data["invoiced"]
    if status == "cancelled":
        assert "$31.50" not in text
worker.rooms.query.return_value = {"Items": [dict(cid="active", expires=time.time()+60),
                                           dict(cid="expired", expires=0)]}
entry["body"] = json.dumps(dict(kind="refresh", room="one"))
worker.handler(event, None)
worker.gateway.post_to_connection.assert_called_once_with(ConnectionId="active", Data=b"refresh")
