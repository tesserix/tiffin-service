# Customer referrals

## Customer journey

1. The inviter shares the member ID or a link from Rewards. The new customer can also type the code in the mobile Account screen.
2. The first verified signup creates a pending referral. An unknown code blocks that signup so the customer can correct or remove it. Signing in again cannot add or replace an inviter.
3. The first order with more than A$30 of delivered food qualifies. Separate orders never combine. For one order delivered over several days, A$15 + A$15 is still pending. Another A$15 from that order qualifies. Cancelled days, fees and point-funded extras add nothing.
4. The friend gets 100 points. The inviter receives 200, 250 or 300 points for the first, second or third tier respectively, using the tier at qualification. Higher custom tiers are capped at 300. Each eligible friend qualifies once.
5. These points are available for existing rewards. Only purchase earnings count toward lifetime tier progression. At the default one cent per point the total bonus per pair is A$3, A$3.50 or A$4.

## Integrity and support

The application uses the existing verified account and delivery transitions. PayID requires receipt verification before delivery. Cash collection relies on staff marking delivery. There is no separate bank reconciliation or device matching. Distinct verified accounts can belong to the same person.

The unique friend ID fixes attribution. Both credits and the qualifying delivery commit together. A unique referral and recipient pair prevents double credits. Neither participant receives the other person's order ID, email or address in the loyalty response. The owner can look up a member in Loyalty and match the referral reference to recent activity. Member history displays the latest 20 ledger entries. The database retains the original record and both ledger entries.

For an authorised investigation, bind the referral UUID as $1 and read the following in the owner context.

```sql
SELECT r.id, r.created_at, r.qualified_at, r.food_cents, r.inviter_points,
       r.qualified_day_id, d.order_id, p.id AS credit_id, p.delta,
       CASE WHEN p.user_id = r.friend_id THEN 'welcome'
            WHEN p.user_id = r.inviter_id THEN 'inviter' END AS recipient
FROM referrals r
LEFT JOIN order_days d ON d.id = r.qualified_day_id
LEFT JOIN points_ledger p ON p.referral_id = r.id
WHERE r.id = $1;
```

A pending record has no credits. A qualified record must have exactly two. Investigate any discrepancy before making a correction. Use the existing audited owner adjustment with a reason and reference for approved corrections.

## Release sequence

Verify the branch in hosted CI. After separate approval for the target database, apply deploy/015.sql following migration 014. Release the API before the web and mobile clients. Existing accounts keep their IDs, balances and tiers. There is no retroactive attribution. No background job or manual approval is needed for qualifying deliveries.
