"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { money, pointsLabel, pointsValue } from "@/lib/format";
import type { LoyaltySummary, LoyaltyTier, Reward } from "@/lib/types";
import { Button, Card, ErrorNote, Loading } from "@/components/ui";
import { useSession } from "@/components/session";

const reasonLabel: Record<string, string> = { earn: "Earned", redeem: "Redeemed", refund: "Refunded", adjust: "Adjustment", referral: "Referral" };

function ReferralCard({ summary, tiers }: { summary: LoyaltySummary; tiers: LoyaltyTier[] }) {
  const [status, setStatus] = useState("");
  async function copyInvite() {
    const link = new URL("/login", window.location.origin);
    link.searchParams.set("ref", summary.loyalty_id);
    link.searchParams.set("next", "/rewards");
    try {
      await navigator.clipboard.writeText(link.href);
      setStatus("Invite link copied.");
    } catch {
      setStatus("Couldn’t copy the link. Share your code instead.");
    }
  }
  return (
    <Card className="space-y-3 text-sm">
      <h2 className="font-semibold">Refer a friend</h2>
      <p>Share your code before your friend signs up. Once delivered food from one order exceeds A$30, they get 100 points and you earn a bonus based on your tier at that time. Delivery fees don’t count.</p>
      <p className="text-muted">{tiers.map((tier, i) => `${tier.name} ${summary.referral_bonuses[Math.min(i, summary.referral_bonuses.length - 1)]}`).join(" · ")} points</p>
      <div className="flex flex-wrap items-center gap-2">
        <code className="select-all font-semibold">{summary.loyalty_id}</code>
        <Button size="sm" variant="soft" onClick={copyInvite}>Copy invite link</Button>
      </div>
      {status && <p role="status">{status}</p>}
      <p className="border-t border-line pt-3">{summary.pending_referrals} pending · {summary.completed_referrals} rewarded · {pointsLabel(summary.referral_points)} earned</p>
      {summary.welcome_pending && <p className="text-brand-dark">Your invite was accepted. Your 100 welcome points are pending a qualifying delivery.</p>}
    </Card>
  );
}

export default function Rewards() {
  const { user, config, ready } = useSession();
  const [loaded, setSum] = useState<LoyaltySummary | null>(null);
  const sum = loaded?.user_id === user?.id ? loaded : null;
  const [rewards, setRewards] = useState<Reward[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api<{ rewards: Reward[] }>("/rewards").then((r) => setRewards(r.rewards)).catch((e: Error) => setError(e.message));
    if (user) api<LoyaltySummary>("/me/loyalty").then(setSum).catch((e: Error) => setError(e.message));
  }, [user]);

  if (!ready || !config) return <Loading />;
  const tiers = config.loyalty.tiers;
  const perDollar = config.loyalty.points_per_dollar;

  return (
    <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-3xl">Rewards</h1>
      <p className="mt-1 text-sm text-muted">
        Earn {perDollar} points for every $1 of food you receive. Points are worth {config.loyalty.point_value_cents}¢ each and can be spent on extras with any order.
      </p>
      <div className="mt-4"><ErrorNote message={error} /></div>

      <div className="mt-4 grid gap-5 lg:grid-cols-[22rem_1fr]">
        <div className="space-y-4">
          {user && sum ? (
            <Card>
              <p className="text-xs font-medium uppercase tracking-wide text-muted">Member ID</p>
              <p className="mt-0.5 font-mono text-lg font-semibold tracking-wider">{sum.loyalty_id}</p>
              <dl className="mt-4 grid grid-cols-2 gap-3 border-t border-line pt-3 text-sm">
                <div><dt className="text-muted">Balance</dt><dd className="text-lg font-semibold tabular-nums">{pointsLabel(sum.balance)}</dd><dd className="text-muted">{pointsValue(sum.balance, sum.point_value_cents)} value</dd></div>
                <div><dt className="text-muted">Tier</dt><dd className="text-lg font-semibold">{sum.tier}</dd>{sum.next_tier && <dd className="text-muted">{pointsLabel(sum.points_to_next)} to {sum.next_tier}</dd>}</div>
              </dl>
              <p className="mt-3 text-xs text-muted">Quote this ID to the kitchen if you need help with your points.</p>
            </Card>
          ) : (
            <Card><p className="text-sm">Sign in to see your points and member ID.</p><Link href="/login?next=/rewards"><Button className="mt-3" size="sm">Sign in</Button></Link></Card>
          )}
          {user && sum && config.loyalty.enabled && <ReferralCard key={sum.user_id} summary={sum} tiers={tiers} />}
          <Card>
            <h2 className="text-sm font-semibold">Tiers</h2>
            <table className="mt-2 w-full text-sm">
              <thead className="text-left text-muted"><tr><th className="py-1 font-medium">Tier</th><th className="py-1 font-medium">Lifetime points</th><th className="py-1 text-right font-medium">Earn rate</th></tr></thead>
              <tbody>{tiers.map((t) => <tr key={t.name} className="border-t border-line"><td className="py-1.5 font-medium">{t.name}</td><td className="py-1.5 tabular-nums">{t.min_lifetime.toLocaleString("en-AU")}+</td><td className="py-1.5 text-right tabular-nums">{t.multiplier_pct}%</td></tr>)}</tbody>
            </table>
          </Card>
        </div>

        <div className="space-y-5">
          <Card>
            <h2 className="text-sm font-semibold">Redeem for</h2>
            {rewards.length === 0 ? <p className="mt-2 text-sm text-muted">No rewards are available right now.</p> : (
              <ul className="mt-2 divide-y divide-line">
                {rewards.map((r) => (
                  <li key={r.id} className="flex items-center justify-between gap-4 py-2.5">
                    <span><span className="font-medium">{r.name}</span>{r.description && <span className="block text-sm text-muted">{r.description}</span>}</span>
                    <span className="text-right text-sm"><span className="font-semibold tabular-nums">{pointsLabel(r.points_cost)}</span><span className="block text-muted">{money(r.points_cost * config.loyalty.point_value_cents)} value</span></span>
                  </li>
                ))}
              </ul>
            )}
            <p className="mt-3 text-sm text-muted">Add an extra to any day at checkout. Points are returned if you cancel that day.</p>
          </Card>
          {sum && (
            <Card>
              <h2 className="text-sm font-semibold">Recent activity</h2>
              {sum.recent.length === 0 ? <p className="mt-2 text-sm text-muted">No activity yet. Points are credited once an order is delivered.</p> : (
                <table className="mt-2 w-full text-sm">
                  <tbody>{sum.recent.map((e, i) => (
                    <tr key={i} className="border-t border-line first:border-0">
                      <td className="py-1.5 text-muted">{new Date(e.at).toLocaleDateString("en-AU", { day: "numeric", month: "short" })}</td>
                      <td className="py-1.5">{reasonLabel[e.reason] ?? e.reason}{e.note && <span className="text-muted"> · {e.note}</span>}
                        {e.referral_id && <small className="block break-all text-muted">Ref {e.referral_id}</small>}
                      </td>
                      <td className={`py-1.5 text-right font-medium tabular-nums ${e.delta < 0 ? "" : "text-leaf"}`}>{e.delta > 0 ? "+" : ""}{e.delta}</td>
                    </tr>
                  ))}</tbody>
                </table>
              )}
            </Card>
          )}
        </div>
      </div>
    </main>
  );
}
