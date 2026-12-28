import Link from "next/link";
import { DeliveryNotice, FoodNotice } from "@/components/CustomerFooter";

export default function Policies() {
  return (
    <main className="mx-auto max-w-2xl space-y-6 px-5 py-8 leading-relaxed">
      <h1 className="font-display text-3xl text-brand">Privacy &amp; ordering terms</h1>
      <FoodNotice />
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">Ordering from Mother’s Den</h2>
        <DeliveryNotice />
        <p>Choose your meals, dates and optional spice level. Check the address, total in Australian dollars and delivery windows before you order. Each day is a separate delivery. Please order before the displayed cut-off. Weekly preorders help our family plan cooking and deliveries.</p>
        <p>Check My orders for acceptance and delivery updates. Delivery times are estimates. For late requests or catering, message us with your date, suburb and number of guests. Please wait for confirmation before making plans.</p>
        <p>Follow the payment instructions on your order. For PayID, use the reference shown and crop unrelated details from any receipt you share. Never send banking passwords or security codes.</p>
        <p>Use My orders to change or cancel a delivery while eligible. Review any cancellation fee before confirming. If something goes wrong, contact us promptly. Your rights under Australian Consumer Law still apply.</p>
      </section>
      <section className="space-y-3">
        <h2 className="text-xl font-semibold">How we use your information</h2>
        <p>We use your sign-in details, contact information, delivery address, orders, messages and payment records to manage your account, prepare meals, deliver, confirm payment and resolve issues. We save your address and coordinates for repeat orders and reuse the driving distance for up to seven days while both locations stay the same. Please leave sensitive medical information out of messages and delivery instructions.</p>
        <p>Authorised team members access details for their roles. We use Google for sign-in and AWS services for hosting, address lookup, routing and notifications. These services may process information outside Australia.</p>
        <p>Reviews are private unless you choose to publish them. Public reviews use a guest alias. Leave personal details out of public comments. Joining our WhatsApp group is optional and may reveal your profile or phone number to other members.</p>
        <p>We use cookies to keep you signed in and browser storage for your cart, preferences and checkout retries. Sign out on shared devices. We keep order and payment records for fulfilment, support and legal record-keeping.</p>
        <p>Update your contact details in your account. To request access, correction or deletion, or raise a privacy concern, <Link className="font-semibold text-brand underline" href="/chat">message our team</Link>. Some financial records may need to be retained by law.</p>
      </section>
      <Link className="inline-block font-semibold text-brand underline" href="/">Back to the menu</Link>
    </main>
  );
}
