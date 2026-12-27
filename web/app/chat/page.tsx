"use client";
import { Suspense, useEffect } from "react";
import { QueueStatus, useActiveChat } from "@/components/Notifications";

import { useRouter, useSearchParams } from "next/navigation";
import { useConversation } from "@/lib/chat";
import { ChatPanel } from "@/components/ChatPanel";
import { Loading } from "@/components/ui";
import { useSession } from "@/components/session";

const poll = (after: number, wait: number) => `/chat?after=${after}&wait=${wait}`;

export default function Chat() {
  return (
    <Suspense>
      <CustomerChat />
    </Suspense>
  );
}
function CustomerChat() {
  const active = useActiveChat();
  const date = useSearchParams().get("date") ?? "";
  const request = /^\d{4}-\d{2}-\d{2}$/.test(date) ? `Could you still take an order for ${date}? ` : "";
  const { user, ready } = useSession();
  const router = useRouter();
  useEffect(() => {
    if (ready && !user) router.replace("/login?next=" + encodeURIComponent("/chat" + window.location.search));
  }, [ready, user, router]);
  const chat = useConversation({
    me: "customer",
    key: user?.id ?? "",
    poll,
    send: "/chat/messages",
    read: "/chat/read",
  });
  if (!user) return <Loading />;
  return (
    <main className="mx-auto flex h-[calc(100dvh-10.25rem)] min-h-96 lg:h-[calc(100dvh-6.75rem)] max-w-2xl flex-col px-4 py-4">
      <div className="mb-3">
        <h1 className="font-display text-2xl">Chat with Mother&apos;s Den</h1>
        <p className="text-sm text-muted">
          Ask about an order, a late request, or anything else. Replies appear here.
        </p>
        {request && <p className="text-sm">Send your request below. An order needs kitchen confirmation.</p>}
        <QueueStatus />
      </div>
      <div className="min-h-0 flex-1 overflow-hidden rounded-2xl border border-line bg-white shadow-panel">
        <ChatPanel
          key={user.id + request}
          typingPath={active ? "/chat/typing" : undefined}
          draft={request}
          me="customer"
          theirName="Mother's Den"
          {...chat}
          onSend={chat.submit}
          onRetry={chat.retry}
          onSeen={chat.markRead}
          empty="No messages yet. Say hello, for example to ask whether a same-day order is still possible after the cut-off."
        />
      </div>
    </main>
  );
}
