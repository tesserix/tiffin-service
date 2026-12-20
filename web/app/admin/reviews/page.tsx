"use client";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import type { ReviewRow } from "@/lib/types";
import { Card, ErrorNote, Loading, Stars } from "@/components/ui";

export default function Reviews() {
  const { data, error } = useLoad(() => api<{ reviews: ReviewRow[] }>("/admin/reviews"), "reviews");
  if (!data) return <Loading />;
  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-semibold">Reviews</h1>
      <ErrorNote message={error} />
      {data.reviews.length === 0 && <Card className="text-muted">No reviews yet. Customers can rate a meal after it is delivered.</Card>}
      <div className="grid gap-3 md:grid-cols-2">
        {data.reviews.map((r, i) => (
          <Card key={i}>
            <div className="flex items-center justify-between"><h2 className="font-semibold">{r.item_name}</h2><Stars value={r.rating} /></div>
            {r.comment && <p className="mt-2 text-[15px]">“{r.comment}”</p>}
            <p className="mt-2 text-sm text-muted">{r.customer_name || "A customer"} · {new Date(r.created_at).toLocaleDateString("en-AU", { day: "numeric", month: "short" })}</p>
          </Card>
        ))}
      </div>
    </div>
  );
}
