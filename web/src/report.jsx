import { useEffect, useRef, useState } from "preact/hooks";
import { apiWithCaptcha } from "./captcha.js";
import { RobotCheck } from "./robot.jsx";

export const reasons = {
  phishing: "Phishing, or it pretends to be someone else",
  malware: "Malware or a harmful download",
  spam: "Spam",
  illegal: "Illegal content",
  other: "Something else",
};

export default function Report() {
  const [reason, setReason] = useState("");
  const [human, setHuman] = useState(false);
  const [problem, setProblem] = useState(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const thanks = useRef();
  const errorFor = (field) => (problem?.field === field ? problem.error : null);

  useEffect(() => {
    if (sent) thanks.current.focus();
  }, [sent]);

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    const form = e.currentTarget;
    if (!human) {
      setProblem({ field: "captcha", error: "Tick this box first." });
      document.getElementById("robot").focus();
      return;
    }
    setBusy(true);
    setProblem(null);
    try {
      await apiWithCaptcha("/api/reports", {
        link: form.link.value, reason, details: form.details.value, email: form.email.value,
      }, () => {});
      setSent(true);
    } catch (err) {
      setProblem(err);
      const field = form.elements[err.field];
      if (field instanceof RadioNodeList) field[0].focus();
      else field?.focus();
    }
    setBusy(false);
  };

  if (sent) {
    return (
      <main>
        <h1 tabIndex={-1} ref={thanks}>
          <span class="stretchy h-long">Thank you.</span>
        </h1>
        <p class="missing">Your report was sent. We'll look at the link and turn it off if it breaks the rules.</p>
        <a class="main-button" href="/">Make a short link</a>
      </main>
    );
  }
  return (
    <main>
      <h1 class="page-title stretchy">Report a short link</h1>
      <form class="panel fields" onSubmit={submit} onInput={() => setProblem(null)} noValidate>
        <div>
          <label for="link">Short link</label>
          <input id="link" class="box" name="link" defaultValue={new URLSearchParams(location.search).get("link") || ""} placeholder={`${location.host}/`} inputMode="url" autocomplete="off" autocapitalize="off" spellcheck={false} aria-describedby="link-error" />
          <p id="link-error" class="error" role="alert">{errorFor("link")}</p>
        </div>
        <fieldset aria-describedby="reason-error">
          <legend>What's wrong with it?</legend>
          {Object.entries(reasons).map(([value, text]) => (
            <label key={value} class="choice">
              <input type="radio" name="reason" value={value} checked={reason === value} onChange={() => setReason(value)} />
              {text}
            </label>
          ))}
          <p id="reason-error" class="error" role="alert">{errorFor("reason")}</p>
        </fieldset>
        <div>
          <label for="details">Details{reason === "other" ? "" : ", if they help"}</label>
          <textarea id="details" class="box" name="details" rows="4" maxLength={2000} aria-describedby="details-error" />
          <p id="details-error" class="error" role="alert">{errorFor("details")}</p>
        </div>
        <div>
          <label for="email">Your email, only if we may write to you about this</label>
          <input id="email" class="box" name="email" type="email" autocomplete="email" aria-describedby="email-error" />
          <p id="email-error" class="error" role="alert">{errorFor("email")}</p>
        </div>
        <p class="error" role="alert">{errorFor("")}</p>
        <div class="controls send">
          <RobotCheck checked={human} error={errorFor("captcha")} onChange={(on) => {
            setHuman(on);
            setProblem(null);
          }} />
          <button class="main-button" type="submit" disabled={busy}>{busy ? "Sending" : "Send report"}</button>
        </div>
      </form>
    </main>
  );
}
