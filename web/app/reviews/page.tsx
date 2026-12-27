import Link from "next/link";
import { ReviewFeed } from "@/components/ReviewFeed";

export default function Reviews() {
  return <main className="mx-auto max-w-5xl space-y-5 px-4 py-7">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div><h1 className="text-2xl font-semibold">Food &amp; chef reviews</h1>
        <p className="mt-1 text-sm text-muted">From verified customers of Mother’s Den. Names are hidden.</p>
      </div>
      <Link className="rounded-lg bg-brand px-4 py-3 text-sm font-semibold text-white" href="/orders">Review a delivered meal</Link>
    </div>
    <ReviewFeed />
  </main>;
}
