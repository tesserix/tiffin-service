export const mealInterests = {
  solo: "Meals for one",
  two: "Weeknight dinners for two",
  student: "Student meals",
  group: "Team lunches and events",
};
export type Interest = keyof typeof mealInterests;
