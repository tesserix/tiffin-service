import type { User } from "./types";

export const groups = {
  Service: ["Kitchen", "Deliveries", "Manual order", "Customers", "Messages"],
  Planning: ["Menu", "Dishes", "Capacity", "Recipes", "Portions"],
  Business: ["Finance", "Expenses", "Inventory", "Reviews", "Loyalty", "Marketing", "Team", "Settings"],
} as const;
export type Tool = typeof groups[keyof typeof groups][number];

export function toolsFor(user: User | null): Tool[] {
  if (user?.is_admin) return Object.values(groups).flat().filter(t => t !== "Expenses");
  const tools: Tool[] = [];
  if (user?.is_chef) tools.push("Kitchen");
  if (user?.is_driver) tools.push("Deliveries");
  if (user?.is_chef) tools.push("Recipes", "Portions", "Reviews", "Expenses");
  return tools;
}

export function capacityUpdate(limit: string, closed: boolean, note: string) {
  if (limit && (!/^\d+$/.test(limit) || !Number.isSafeInteger(Number(limit)))) {
    throw new Error("Enter a whole number or leave the limit blank.");
  }
  return { closed, note, max_meals: limit === "" ? null : Number(limit) };
}

export function cents(price: string) {
  const amount = Math.round(Number(price) * 100);
  if (!/^\d+(\.\d{1,2})?$/.test(price) || !Number.isSafeInteger(amount) || amount <= 0) {
    throw new Error("Enter a positive dollar amount with up to two decimal places.");
  }
  return amount;
}
