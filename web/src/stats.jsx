import { useEffect, useRef, useState } from "preact/hooks";
import "./stats.css";

const number = new Intl.NumberFormat();
// The day is a date without a time, so read and show it as UTC.
const read = (day) => new Date(`${day}T00:00:00Z`);
const short = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", timeZone: "UTC" });
const full = new Intl.DateTimeFormat(undefined, { dateStyle: "full", timeZone: "UTC" });
const count = (n, one, many) => `${number.format(n)} ${n === 1 ? one : many}`;
const clicks = (n) => count(n, "click", "clicks");

// The next of 1, 2, 5, 10, 20, 50, ... that is even or 1, so half of it is a
// whole number too.
function top(n) {
  for (let ten = 1; ; ten *= 10) for (const x of [2, 4, 10]) if (n <= x * ten) return n <= 1 ? 1 : x * ten;
}

function Chart({ days }) {
  const [at, setAt] = useState(null);
  const box = useRef();
  const high = top(Math.max(...days.map((d) => d.clicks)));
  const ticks = high === 1 ? [1] : [high, high / 2];
  const sum = days.reduce((n, d) => n + d.clicks, 0);
  const point = (e) => {
    const r = box.current.getBoundingClientRect();
    setAt(Math.max(0, Math.min(days.length - 1, Math.floor(((e.clientX - r.left) / r.width) * days.length))));
  };
  const key = (e) => {
    const now = at ?? days.length - 1;
    const next = { ArrowLeft: now - 1, ArrowRight: now + 1, Home: 0, End: days.length - 1 }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    setAt(Math.max(0, Math.min(days.length - 1, next)));
  };
  const day = days[at];
  const side = at / (days.length - 1);
  return (
    <figure class="chart">
      <div class="plot">
        {ticks.map((t) => (
          <div key={t} class="grid" style={{ bottom: `${(t / high) * 100}%` }}><span>{number.format(t)}</span></div>
        ))}
        <div ref={box} class={days.length > 31 ? "bars many" : "bars"} role="img" tabIndex={0}
          aria-label={`Clicks per day, ${clicks(sum)} in ${days.length} days. The table below has all numbers.`}
          onPointerMove={point} onPointerDown={point} onPointerLeave={() => setAt(null)} onFocus={() => setAt(at ?? days.length - 1)} onBlur={() => setAt(null)} onKeyDown={key}>
          {days.map((d, i) => (
            <div key={d.day} class={i === at ? "slot at" : "slot"}>
              {d.clicks > 0 && <div class="bar" style={{ height: `${(d.clicks / high) * 100}%` }} />}
            </div>
          ))}
        </div>
        {day && (
          <div class="tip" aria-live="polite" style={{ left: `${side * 100}%`, transform: `translateX(${-side * 100}%)` }}>
            <strong>{clicks(day.clicks)}</strong>
            <span>{full.format(read(day.day))}</span>
            {day.bots > 0 && <span>{count(day.bots, "bot", "bots")}</span>}
          </div>
        )}
      </div>
      <div class="ends"><span>{short.format(read(days[0].day))}</span><span>{short.format(read(days.at(-1).day))}</span></div>
    </figure>
  );
}

function Top({ title, list, names = {} }) {
  if (!list.length) return null;
  const most = list[0].count;
  return (
    <section>
      <h3>{title}</h3>
      <ul>
        {list.map((x) => (
          <li key={x.name}>
            <span>{names[x.name] ?? x.name}</span>
            <span>{number.format(x.count)}</span>
            <div style={{ width: `${(x.count / most) * 100}%` }} />
          </li>
        ))}
      </ul>
    </section>
  );
}

// load(days) returns a promise for the numbers.
export default function Stats({ load }) {
  const [period, setPeriod] = useState(30);
  const [data, setData] = useState(null);
  const [problem, setProblem] = useState("");
  useEffect(() => {
    let current = true;
    setProblem("");
    load(period).then((out) => current && setData(out), (err) => current && setProblem(err.error));
    return () => (current = false);
  }, [period]);

  if (problem) return <p class="error" role="alert">{problem}</p>;
  if (!data) return null;
  const active = data.days.filter((d) => d.clicks || d.bots).reverse();
  return (
    <div class="stats">
      <div class="stats-head">
        <p><strong>{number.format(data.total)}</strong> {data.total === 1 ? "click" : "clicks"} in all</p>
        <div class="period" role="group" aria-label="Period">
          {[7, 30, 90].map((n) => (
            <button key={n} type="button" class="quiet-button" aria-pressed={n === period} onClick={() => setPeriod(n)}>{n} days</button>
          ))}
        </div>
      </div>
      {data.total_bots > 0 && <p class="soft">Not counting {count(data.total_bots, "visit", "visits")} by bots and link previews.</p>}
      <Chart days={data.days} />
      <div class="tops">
        <Top title="Came from" list={data.referrers} names={{ "": "Opened directly, or unknown", "*": "Other sites" }} />
        <Top title="Browsers" list={data.browsers} />
        <Top title="Systems" list={data.systems} />
      </div>
      {active.length > 0 && (
        <details>
          <summary>Show as a table</summary>
          <table>
            <thead><tr><th>Day</th><th>Clicks</th><th>Bots</th></tr></thead>
            <tbody>
              {active.map((d) => <tr key={d.day}><td>{full.format(read(d.day))}</td><td>{number.format(d.clicks)}</td><td>{number.format(d.bots)}</td></tr>)}
            </tbody>
          </table>
        </details>
      )}
    </div>
  );
}
