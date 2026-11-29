import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Privacy and cookies",
  description: "What this website stores and what it does not.",
};

// Written from what the site actually does today. If you add analytics,
// fonts from a third party, a form, or anything that sets a cookie, update
// this page and the consent banner (consent.tsx) in the same change.
export default function PrivacyPage() {
  return (
    <main className="mx-auto w-full max-w-3xl flex-1 px-4 py-12 sm:px-6">
      <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">Privacy and cookies</h1>
      <p className="mt-3 text-lg leading-relaxed text-muted">
        Short version: this website does not track you, runs no ads, and asks for no personal details.
      </p>

      <div className="doc mt-8">
        <h2 id="what-we-collect">What this website collects</h2>
        <p>
          Nothing about you, by itself. It has no accounts, no forms, no comments, no analytics and no advertising. We do
          not sell or share data, because we do not collect any.
        </p>
        <p>
          Like any website, whoever hosts it may keep ordinary server logs (such as your IP address, the page and the time)
          to keep the site running and secure. Those logs are kept by the hosting provider under its own policy, and we do
          not use them to identify or follow you.
        </p>

        <h2 id="cookies">Cookies</h2>
        <table>
          <thead>
            <tr>
              <th scope="col">Name</th>
              <th scope="col">What it is for</th>
              <th scope="col">Lasts</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td><code>aspis_consent</code></td>
              <td>Remembers your answer to the cookie banner, so it does not ask on every page.</td>
              <td>About 6 months</td>
            </tr>
          </tbody>
        </table>
        <p>
          That is the only cookie. It is set by this site, only holds your choice and the date you made it, and is needed
          to respect that choice, so it is stored even if you pick &quot;Essential only&quot;.
        </p>
        <p>
          Optional cookies (analytics) are off unless you turn them on. None are in use today. If we add any, they will not
          load until you allow them, and this page will say what they do.
        </p>
        <p>
          You can change your answer at any time with <strong>Cookie settings</strong> in the footer, or by deleting the
          cookie in your browser.
        </p>

        <h2 id="fonts">Fonts</h2>
        <p>
          The fonts are downloaded when the site is built and served from this site. Your browser does not contact Google
          or any other font service when you visit.
        </p>

        <h2 id="other-sites">Links to other sites</h2>
        <p>
          The download and install links go to GitHub, which hosts the releases, the install scripts and the Homebrew and
          Scoop files. When you follow one, GitHub sees your request under its own{" "}
          <a href="https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement">privacy statement</a>.
        </p>

        <h2 id="the-tools">The asp and aspd programs</h2>
        <p>
          These are separate from the website. They talk only to your own servers over SSH. The one outside call is{" "}
          <code>asp update</code>, which asks GitHub whether a newer release exists. Nothing else is sent to us, because
          there is no Aspis cloud service.
        </p>

        <h2 id="your-rights">Your rights</h2>
        <p>
          Under data protection law such as the GDPR you can ask what data an organisation holds about you, have it
          corrected or deleted, object to its use, and complain to your local data protection authority. Because this site
          holds no personal data about visitors, there is normally nothing to access or delete, but you are welcome to ask.
        </p>

        <h2 id="contact">Contact</h2>
        <p>
          Questions about this page: open an issue at{" "}
          <a href="https://github.com/ichigo-k/aspis-releases/issues">github.com/ichigo-k/aspis-releases</a>.
        </p>
        <p className="text-sm text-muted">Last updated 28 November 2026.</p>
      </div>

      <p className="mt-10">
        <Link href="/" className="text-accent underline underline-offset-4">
          ← Back to the home page
        </Link>
      </p>
    </main>
  );
}
