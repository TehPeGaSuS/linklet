import { span } from "./util.js";

export default function Privacy() {
  const { expire: days, cloudflare } = document.documentElement.dataset;
  const expire = Number(days);
  return (
    <main>
      <h1 class="page-title stretchy">Privacy</h1>
      <div class="panel prose">
        <p>You don't need an account, there are no ads, and nobody follows you around. This is what Linklet, the program behind this site, keeps.</p>
        <h2>When you make a link</h2>
        <p>The short link, where it goes and when it was made. Not who made it. Anyone with the short link can see where it goes.</p>
        <p>When you delete it, where it went and its numbers are deleted too. Only the ending is kept, so that nobody else can take it over.{expire > 0 && ` The same happens 90 days after a link expired because nobody clicked it for ${span(expire)}.`}</p>
        <h2>When you click a link</h2>
        <p>One more click is added to the total for that day, for the site you came from, and for your kind of browser and system. Nothing about you alone is saved. The maker of the link and the people who run this site can see these totals.</p>
        <h2>Your address</h2>
        <p>To stop spam, your network address is kept in memory for about a day when you make or report a link. It is not saved with the link. Wrong passwords for the admin panel are logged with the address they came from.</p>
        <h2>When you report a link</h2>
        <p>What you write, and your email address if you give one, until the report is dealt with. Your address is only saved in a scrambled form, to count several reports from one person as one.</p>
        <h2>In your browser</h2>
        <p>Your list of links and your choice of theme are saved in your browser, and never sent here on their own. Clear the data of this site in your browser to remove them. Visitors get no cookies. Only the people who run this site get one, when they log in.</p>
        <h2>Around it</h2>
        {cloudflare === "true" && <p>Your visit reaches this site through Cloudflare, a company that carries traffic for many sites. It can see your address and which pages and short links you open here.</p>}
        <p>The web server that passes your visit on to Linklet may keep its own log. Ask the people who run this site about that.</p>
      </div>
    </main>
  );
}
