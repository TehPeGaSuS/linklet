import { useQR } from "./qrbutton.jsx";

const date = new Intl.DateTimeFormat(undefined, { dateStyle: "long" });

// What /ending+ shows.
export default function Preview() {
  const { to, short, made, warn } = document.documentElement.dataset;
  const [qrButton, qr] = useQR(short);
  const slug = short.split("/").pop();
  return (
    <main>
      <h1 class="page-title stretchy">Where this link goes</h1>
      <div class="panel fields own">
        <div>
          <p class="own-link stretchy">{short.replace(/^https?:\/\//, "")}</p>
          <p class="soft">Made on {date.format(made * 1000)}</p>
        </div>
        <div>
          <p class="soft">It goes to</p>
          <p class="warned-to">{to}</p>
        </div>
        {warn === "true" && <p class="error">This link was reported several times, or it leads to a site on a blocklist. It may try to steal passwords or harm your device.</p>}
        <div>
          <div class="own-actions">
            {/* Through the short link, so that the warning page is not skipped. */}
            <a class="main-button" href={short} rel="nofollow">Continue</a>
            {qrButton}
            <a class="quiet-button" href={`/report?link=${encodeURIComponent(slug)}`}>Report</a>
          </div>
          {qr}
        </div>
      </div>
    </main>
  );
}
