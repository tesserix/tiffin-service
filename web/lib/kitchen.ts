// Count the labels and newlines stored by CreateReq.notes as well as customer input.
export function notesRemaining(dietary: string, spice: string, requests: string) {
  const lines = [
    dietary && (spice || requests ? "Allergies & dietary requirements: " + dietary : dietary),
    spice && "Spice level: " + spice,
    requests && "Special requests: " + requests,
  ];
  return 500 - Array.from(lines.filter(Boolean).join("\n")).length;
}
