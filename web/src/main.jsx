import { render } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import "@fontsource-variable/anybody/standard.css";
import "@fontsource-variable/atkinson-hyperlegible-next/wght.css";
import "./style.css";
import { apiWithCaptcha } from "./captcha.js";
import Manage from "./manage.jsx";
import { MyLinks, remember } from "./mylinks.jsx";
import { useQR } from "./qrbutton.jsx";
import Preview from "./preview.jsx";
import Privacy from "./privacy.jsx";
import Report from "./report.jsx";
import { RobotCheck } from "./robot.jsx";
import { copyText, widthFor, endTime, span } from "./util.js";

const storedTheme = () => {
  try {
    return localStorage.getItem("theme");
  } catch {
    return null;
  }
};

function useTheme() {
  const media = matchMedia("(prefers-color-scheme: dark)");
  const [chosen, setChosen] = useState(storedTheme);
  const [system, setSystem] = useState(media.matches ? "dark" : "light");
  useEffect(() => {
    const change = (e) => setSystem(e.matches ? "dark" : "light");
    media.addEventListener("change", change);
    return () => media.removeEventListener("change", change);
  }, []);
  const theme = chosen || system;
  useLayoutEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);
  const toggle = () => {
    const next = theme === "dark" ? "light" : "dark";
    setChosen(next);
    try {
      localStorage.setItem("theme", next);
    } catch {}
  };
  return [theme, toggle];
}

function Form({ onDone }) {
  const [url, setURL] = useState("");
  const [slug, setSlug] = useState("");
  const [expires, setExpires] = useState("");
  const [problem, setProblem] = useState(null);
  const [busy, setBusy] = useState(""); // what the button says meanwhile
  const [human, setHuman] = useState(false);
  const urlBox = useRef();
  const slugBox = useRef();
  const formBox = useRef();

  useEffect(() => urlBox.current.focus(), []);
  useLayoutEffect(() => {
    // Only for browsers that can't grow the box by themselves.
    if (CSS.supports("field-sizing", "content")) return;
    const box = urlBox.current;
    const fit = () => {
      box.style.height = "auto";
      box.style.height = `${box.scrollHeight}px`;
    };
    fit();
    document.fonts?.ready.then(fit);
    addEventListener("resize", fit);
    return () => removeEventListener("resize", fit);
  }, [url]);

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    if (url.trim() && !human) {
      setProblem({ field: "captcha", error: "Tick this box first." });
      document.getElementById("robot").focus();
      return;
    }
    setBusy("Checking");
    setProblem(null);
    try {
      onDone(await apiWithCaptcha("/api/links", { url, slug, expires }, () => setBusy("Shortening")));
    } catch (err) {
      setProblem(err);
      setBusy("");
      if (err.field === "slug") slugBox.current.focus();
      else urlBox.current.focus();
    }
  };
  const errorFor = (field) => (problem?.field === field ? problem.error : null);

  return (
    <form class="panel" onSubmit={submit} ref={formBox} noValidate>
      <label class="offscreen" for="url">Long link</label>
      <textarea
        id="url"
        ref={urlBox}
        class="stretchy"
        rows="1"
        value={url}
        style={{ fontStretch: `${widthFor(url, 14, 1.4)}%` }}
        placeholder="Paste your link"
        inputMode="url"
        autocomplete="off"
        autocapitalize="off"
        spellcheck={false}
        aria-invalid={!!errorFor("url")}
        aria-describedby="url-error"
        onInput={(e) => {
          // A link is one line, even when it was copied from wrapped text.
          const value = e.target.value.replace(/[\r\n]+/g, "");
          e.target.value = value;
          setURL(value);
          setProblem(null);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.isComposing) {
            e.preventDefault();
            formBox.current.requestSubmit();
          }
        }}
      />
      <p id="url-error" class="error" role="alert">{errorFor("url") || errorFor("")}</p>
      <div class="controls">
        <div class="choices">
          <div class="ending">
            <label for="slug">Ending, or empty for a random one</label>
            <div class="ending-box">
              <span>{location.host}/</span>
              <input
                id="slug"
                ref={slugBox}
                value={slug}
                maxLength={64}
                autocomplete="off"
                autocapitalize="off"
                spellcheck={false}
                aria-invalid={!!errorFor("slug")}
                aria-describedby="slug-error"
                onInput={(e) => {
                  setSlug(e.target.value);
                  setProblem(null);
                }}
              />
            </div>
            <p id="slug-error" class="error" role="alert">{errorFor("slug")}</p>
          </div>
          <div class="life">
            <label for="life">How long it works</label>
            <div class="pick">
            <select id="life" class="box" value={expires} onChange={(e) => setExpires(e.target.value)}>
                <option value="">{Number(document.documentElement.dataset.expire) > 0 ? "While people use it" : "For good"}</option>
                <option value="1h">1 hour</option>
                <option value="1d">1 day</option>
                <option value="1w">1 week</option>
                <option value="30d">30 days</option>
                <option value="90d">90 days</option>
              </select>
          </div>
          </div>
        </div>
        <RobotCheck checked={human} error={errorFor("captcha")} onChange={(on) => {
          setHuman(on);
          setProblem(null);
        }} />
        <button class="main-button" type="submit" disabled={!!busy}>
          {busy || "Shorten"}
        </button>
      </div>
    </form>
  );
}

function Result({ link, onAgain }) {
  const [copied, setCopied] = useState("");
  const [qrButton, qr] = useQR(link.short_url);
  const heading = useRef();
  const shortBox = useRef();
  const short = link.short_url.replace(/^https?:\/\//, "");
  // The widest letters that keep the link on one line.
  useLayoutEffect(() => {
    const box = shortBox.current;
    const fit = () => {
      box.classList.add("measuring");
      let width = 150;
      do box.style.setProperty("--fit", `${width}%`);
      while (box.scrollWidth > box.clientWidth && (width -= 5) >= 50);
      box.classList.remove("measuring");
    };
    fit();
    document.fonts?.ready.then(fit);
    const refit = () => {
      box.classList.add("still"); // or the animation would play again
      fit();
    };
    addEventListener("resize", refit);
    return () => removeEventListener("resize", refit);
  }, [short]);
  useEffect(() => heading.current.focus(), []);
  const copy = async (text, done) => {
    try {
      await copyText(text);
      setCopied(done);
    } catch {
      setCopied("Select the link and copy it by hand");
    }
  };
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(""), 2500);
    return () => clearTimeout(timer);
  }, [copied]);

  return (
    <section class="panel">
      <h2 class="offscreen" tabIndex={-1} ref={heading}>Your short link</h2>
      <a class="short stretchy" href={link.short_url} ref={shortBox}>{short}</a>
      <p class="goes-to">
        Goes to <span class="long stretchy" title={link.url}>{link.url}</span>
      </p>
      {link.ends_at > 0 && <p class="stops">Stops working on {endTime(link.ends_at)}</p>}
      <div class="controls result-controls">
        <button class="main-button" type="button" onClick={() => copy(link.short_url, "Copied")}>Copy link</button>
        {qrButton}
        <button class="quiet-button" type="button" onClick={onAgain}>Shorten another</button>
        <span class="copied" role="status">{copied}</span>
      </div>
      {qr}
      <div class="keep">
        <p>Save the manage link if you may want to change or delete this link later. Anyone who has it can do that, so keep it to yourself.</p>
        <button class="quiet-button" type="button" onClick={() => copy(link.manage_url, "Manage link copied")}>Copy manage link</button>
        <a class="quiet-button" href={link.manage_url}>Manage</a>
      </div>
    </section>
  );
}

function Home() {
  const [link, setLink] = useState(null);
  const paused = document.documentElement.dataset.paused;
  const expire = Number(document.documentElement.dataset.expire);
  return (
    <main>
      <h1>
        <span class="stretchy h-long">Long link in,</span>
        <span class="stretchy h-short">short link out.</span>
      </h1>
      {paused ? <p class="panel paused">{paused}</p> : link ? <Result link={link} onAgain={() => setLink(null)} /> : <Form onDone={(made) => {
        remember(made);
        setLink(made);
      }} />}
      {!paused && (
        <p class="note">
          No account needed. {expire > 0 && `Links expire after ${span(expire)} without clicks. `}Add + to the end of any short link to see where it goes.
        </p>
      )}
      <MyLinks />
    </main>
  );
}

function Notice({ title, children }) {
  return (
    <main>
      <h1>
        <span class="stretchy h-long">{title}</span>
      </h1>
      <p class="missing">{children}</p>
      <a class="main-button" href="/">Make a short link</a>
    </main>
  );
}

function Expired() {
  const { expire, until, chosen } = document.documentElement.dataset;
  const day = new Intl.DateTimeFormat(undefined, { dateStyle: "long" }).format(until * 1000);
  return (
    <Notice title="Expired.">
      {chosen === "true"
        ? "This link was made to work only for a limited time, and that time is over."
        : `Nobody used this link for ${expire > 0 ? span(Number(expire)) : "a long time"}, so it stopped working.`} If you made it, open its manage link before {day} to bring it back.
    </Notice>
  );
}

function Warning() {
  const to = document.documentElement.dataset.to;
  return (
    <main>
      <h1>
        <span class="stretchy h-long">Careful.</span>
      </h1>
      <p class="missing">
        This link was reported several times, or it leads to a site on a blocklist. It may try to steal passwords or harm your device.
      </p>
      <div class="panel">
        <p class="warned-label">It goes to</p>
        <p class="warned-to">{to}</p>
        <div class="controls result-controls">
          <a class="main-button" href="/">Don't go there</a>
          <a class="quiet-button" href={to} rel="noreferrer nofollow">Continue anyway</a>
        </div>
      </div>
    </main>
  );
}

// If you run a changed version, let this lead to your own source code. The
// licence asks for it.
const SOURCE = "https://github.com/TehPeGaSuS/linklet";

function Footer() {
  const { page, version = "" } = document.documentElement.dataset;
  if (["admin", "report", "preview", "privacy"].includes(page)) return null;
  const link = page === "warning" ? `?link=${encodeURIComponent(location.pathname.slice(1))}` : "";
  return (
    <footer>
      <a class="text-link" href={`/report${link}`}>Report a short link</a>
      {page === "home" && <a class="text-link" href="/api">API</a>}
      {page === "home" && <a class="text-link" href="/privacy">Privacy</a>}
      {page === "home" && <a class="text-link" href={SOURCE}>Source code</a>}
      {page === "home" && <span class="version">Linklet {/^\d+\./.test(version) ? `v${version}` : version}</span>}
    </footer>
  );
}

function Page() {
  // The server says which page this is, see Server.page.
  switch (document.documentElement.dataset.page) {
    case "admin":
      return <AdminPage />;
    case "disabled":
      return <Notice title="Turned off.">This link was turned off, so it doesn't lead anywhere right now.</Notice>;
    case "deleted":
      return <Notice title="Deleted.">This link was deleted and won't come back.</Notice>;
    case "expired":
      return <Expired />;
    case "report":
      return <Report />;
    case "manage":
      return <Manage />;
    case "privacy":
      return <Privacy />;
    case "preview":
      return <Preview />;
    case "warning":
      return <Warning />;
    case "missing":
      return (
        <Notice title="Nothing here.">
          No link ends in <strong>{decodeSafely(location.pathname.slice(1))}</strong>. Check it for typos, or ask whoever sent it to you.
        </Notice>
      );
    default:
      return <Home />;
  }
}

// Visitors don't download the panel.
function AdminPage() {
  const [Admin, setAdmin] = useState(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    import("./admin.jsx").then((m) => setAdmin(() => m.default), () => setFailed(true));
  }, []);
  if (failed) return <p class="error" role="alert">The panel could not be loaded. Reload the page to try again.</p>;
  return Admin && <Admin />;
}

function decodeSafely(text) {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

function App() {
  const [theme, toggle] = useTheme();
  return (
    <>
      <header>
        <a class="wordmark stretchy" href="/">Linklet</a>
        <nav class="top">
          {document.documentElement.dataset.page !== "admin" && <a class="quiet-button small" href="/admin">Admin panel</a>}
          <button class="quiet-button small" type="button" onClick={toggle}>
            {theme === "dark" ? "Light theme" : "Dark theme"}
          </button>
        </nav>
      </header>
      <Page />
      <Footer />
    </>
  );
}

render(<App />, document.getElementById("app"));
