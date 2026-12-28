// The longer the text, the narrower the letters: 150% wide down to 50%.
export const widthFor = (text, start, step) =>
  Math.round(Math.max(50, Math.min(150, 150 - (text.length - start) * step)));

export async function copyText(text) {
  if (navigator.clipboard) return navigator.clipboard.writeText(text);
  // Plain http on another machine has no clipboard API.
  const area = document.createElement("textarea");
  area.value = text;
  area.className = "offscreen";
  document.body.append(area);
  area.select();
  const ok = document.execCommand("copy");
  area.remove();
  if (!ok) throw new Error("copy failed");
}

// GET, or POST when there is a body. Throws { status, field, error }.
export async function api(path, body) {
  let res, out;
  try {
    res = await fetch(path, body && {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    out = await res.json();
  } catch {
    throw { status: 0, field: "", error: "Linklet can't be reached. Check your connection and try again." };
  }
  if (!res.ok) throw { ...out, status: res.status };
  return out;
}

// "a year", or for example "90 days"
export const span = (days) => (days === 365 ? "a year" : `${days} days`);

const moment = new Intl.DateTimeFormat(undefined, { dateStyle: "long", timeStyle: "short" });
export const endTime = (seconds) => moment.format(seconds * 1000);
