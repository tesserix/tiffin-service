"""Mother's Den FIFO consumer. No email addresses or message data in logs."""
from datetime import date
from html import escape
import json
import os
import time

import boto3
from boto3.dynamodb.conditions import Key
from botocore.config import Config

db = boto3.resource("dynamodb")
rooms = db.Table(os.environ["TABLE"])
receipts = db.Table(os.environ["RECEIPTS"])
gateway = boto3.client("apigatewaymanagementapi", endpoint_url=os.environ["ENDPOINT"])
ses = boto3.client("sesv2", config=Config(retries={"total_max_attempts": 1}, read_timeout=6, connect_timeout=3))
ORDERS = "https://mothersden.fe3dr.com/orders"
TITLES = {
    "placed": "Order received",
    "accepted": "Your meal is confirmed",
    "updated": "Order updated",
    "out_for_delivery": "Your meal is on its way",
    "delivered": "Your meal was delivered",
    "cancelled": "Delivery cancelled",
}


def money(cents):
    return f"${cents // 100:,}.{cents % 100:02d}"


def utf8(value):
    return {"Data": value, "Charset": "UTF-8"}


def content(data):
    event = data["event"]
    title = TITLES[event]
    reference = data["order"][:8].upper()
    lines = []
    if event == "placed":
        lines.append("Thank you for your order. We’ll confirm each delivery when the kitchen accepts it.")
    total = 0
    for day in data["days"]:
        lines.extend(["", date.fromisoformat(day["date"]).strftime("%A, %d %B %Y")])
        if event == "cancelled":
            lines.append("Cancellation fee: " + money(day["fee"]))
            continue
        for item in day["items"] or []:
            lines.append(f'{item["qty"]} × {item["name"]}   {money(item["unit"] * item["qty"])}')
        for reward in day["rewards"] or []:
            lines.append(f'{reward["qty"]} × {reward["name"]} (reward)')
        lines.append("Delivery   " + money(day["delivery"]))
        lines.append("Day total   " + money(day["total"]))
        total += day["total"]
    if event == "placed":
        if data["carried"]:
            lines.append("Previous cancellation fees   " + money(data["carried"]))
        lines.extend(["", "Order total (AUD)   " + money(total + data["carried"])])
    if event != "cancelled":
        method = {"cod": "Cash on delivery", "payid": "PayID", "stripe": "Card"}[data["method"]]
        lines.append("Payment method: " + method)
        if data["method"] == "payid" and all(d["received"] for d in data["days"]):
            lines.append("PayID receipt verified for this delivery.")
    if data["invoiced"]:
        lines.extend(["", "Your invoice is ready. Sign in to My orders to download your PDF."])
    detail = "\n".join(lines).strip()
    text = f"Mother’s Den • Order #{reference}\n{title}\n\n{detail}\n\nView your order: {ORDERS}"
    html = f"""<!doctype html><html lang="en"><body style="background:#f6f6f0;padding:20px;color:#18382b;font:16px/1.6 Arial,sans-serif">
    <div style="max-width:540px;margin:auto;padding:28px;background:#fff;border-top:5px solid #1f4d3a;border-radius:12px">
    <strong>Mother’s Den</strong> &nbsp; · &nbsp; Order #{escape(reference)}
    <h1 style="font-size:25px">{title}</h1>
    <p>{escape(detail).replace(chr(10), '<br>')}</p>
    <a style="display:inline-block;padding:12px 18px;background:#1f4d3a;color:white;text-decoration:none;border-radius:8px" href="{ORDERS}">View my orders</a>
    <p style="font-size:13px;color:#50695e">For help with a delivery, sign in and open Chat.</p></div></body></html>"""
    return {"Subject": utf8(f"Mother’s Den · {title} · #{reference}"),
            "Body": {"Text": utf8(text), "Html": utf8(html)}}


def email(data, key):
    # SES has no idempotency token. Quarantine ambiguous sends for inspection
    # rather than automatically sending a second copy after a timeout.
    current = receipts.get_item(Key={"event_id": key}, ConsistentRead=True).get("Item")
    if current and current["state"] == "sent":
        return
    message = content(data)
    receipt = dict(event_id=key, state="sending", expires=int(time.time())+60*86400)
    receipts.put_item(Item=receipt, ConditionExpression="attribute_not_exists(event_id)")
    try:
        response = ses.send_email(
            FromEmailAddress="Mother's Den <orders@fe3dr.com>",
            Destination={"ToAddresses": [data["recipient"]]},
            Content={"Simple": message},
            EmailTags=[{"Name": "service", "Value": "mothersden"}, {"Name": "event", "Value": data["event"]}])
    except ses.exceptions.TooManyRequestsException:
        receipts.delete_item(Key={"event_id": key})
        raise
    receipt.update(state="sent", ses_id=response["MessageId"])
    receipts.put_item(Item=receipt)


def refresh(room):
    query = dict(IndexName="rooms", KeyConditionExpression=Key("room").eq(room))
    while True:
        page = rooms.query(**query)
        for peer in page["Items"]:
            if peer["expires"] > time.time():
                try:
                    gateway.post_to_connection(ConnectionId=peer["cid"], Data=b"refresh")
                except gateway.exceptions.GoneException:
                    continue
        if not page.get("LastEvaluatedKey"):
            break
        query["ExclusiveStartKey"] = page["LastEvaluatedKey"]


def handler(event, context):
    for record in event["Records"]:
        try:
            data = json.loads(record["body"])
            if data["kind"] == "refresh":
                refresh(data["room"])
            elif data["kind"] == "email":
                email(data, record["attributes"]["MessageDeduplicationId"])
            else:
                raise ValueError("unknown event")
        except Exception as exc:
            raise RuntimeError("delivery failed: " + type(exc).__name__) from None
