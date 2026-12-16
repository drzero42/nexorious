# Browser helper privacy policy and store requirements: research

Research for [#1918](https://github.com/drzero42/nexorious/issues/1918): what the privacy text of
the Nexorious Browser helper (`extension/`) must say, and what else must be true of the helper and
its listings, so that it passes review on the Chrome Web Store and addons.mozilla.org (AMO) and
stays within the law for a hobby open-source maintainer in Denmark. Gathered 2026-12-16 from the
Chrome Web Store program policies and developer docs, Mozilla's Extension Workshop, MDN, EUR-Lex,
the EDPB and the Danish authorities, and checked against the helper's code at `0f6f4f8c`. The
date each source page shows as last updated is in [Sources](#sources).

Markers used below:

- **[doc]**: stated in official documentation or law (the linked page).
- **[code]**: verified in our code or manifests.
- **[inferred]**: my conclusion, not stated in any source.

## Summary and recommendation

**A privacy policy is required by the Chrome Web Store, recommended by AMO and, as far as I can
tell, not required by law.** The helper reads authentication cookies and sign-in codes, which the
Chrome Web Store counts as user data, and every product that handles user data must link an
accurate privacy policy in the dashboard's privacy policy field, even when the data stays on the
device **[doc]**. AMO's FAQ says a privacy policy is no longer required to be hosted on AMO and
recommends linking one **[doc]**. The GDPR obliges a controller to inform people, and the
maintainer never receives any data, so is not a controller of it **[inferred]**.

**The issue's brief is right in its main points**, with these gaps and corrections:

1. **The Limited Use statement has no fixed wording.** The policy gives an example sentence that
   talks about "information received from Google APIs", which does not fit an extension; the FAQ
   says the developer writes the statement. It must sit on the project's homepage or one click
   from it, and the privacy policy counts **[doc]**. Write our own sentence naming the helper.
2. **The privacy text must name every party the data goes to** **[doc]**: the user's own
   Nexorious and whoever operates it. The brief says "where it goes" but not who operates it.
3. **Local-only handling must be disclosed too** **[doc]**: the popup reading the active tab's
   `application-name` meta tag, the list of paired addresses in `storage.local`, and the pending
   Pairing in `storage.session`. The brief covers "what it keeps" but not what it reads without
   passing on.
4. **Say who is responsible and how to reach them**, and how to remove what the helper holds
   (unpair, remove host permissions, uninstall). Chrome's FAQ suggests access/deletion and
   retention; the GDPR's Article 13 list is the model **[doc]**.
5. **The brief misses the `http://` question.** The Chrome Web Store requires user data to be
   transmitted "via modern cryptography" and AMO requires "encryption when transporting data
   remotely" **[doc]**. The helper itself sends nothing over the network (it posts the value to
   the page in the same browser), but a Pairing may be an `http://` address, and the page then
   sends the sign-in to the server in clear text **[code]**. The privacy text should say so and
   advise HTTPS; whether reviewers accept `http://` Pairings is open.

**Nothing in the code or manifests must change before listing**, but three things are worth
deciding first (see [Open questions and risks](#open-questions-and-risks)): whether to add
`websiteContent` to Firefox's `data_collection_permissions`, whether to warn or refuse on
`http://` Pairings outside a LAN, and how an AMO reviewer gets a Nexorious to test against
(AMO requires testing credentials when an account is needed) **[doc]**.

**A GitHub blob URL should do as the privacy policy URL** **[inferred]**: no source forbids it.
The Chrome Web Store rejects a link that is broken, not accessible, not a privacy policy, or
silent about data collection, use, handling and sharing **[doc]**, so the file must never move or
be renamed once listed.

## What the helper does with data

All **[code]**, at `extension/src/` and `extension/manifests/`.

| Data | Read how | Goes to | Kept |
|---|---|---|---|
| Humble Bundle `ory_session_*` cookie (as `name=value`) | `cookies.getAll` on `humblebundle.com` in the Handoff's cookie store (`storefronts.js`) | The paired Nexorious page that asked, by `window.postMessage` to that origin only (`content.js`) | Not stored or logged |
| PlayStation `npsso` cookie value | `cookies.getAll` on `ca.account.sony.com` | Same | Not stored or logged |
| Epic Games Store `authorizationCode` | Chrome: `scripting.executeScript` reads the `<pre>` of the JSON page. Firefox: `webRequest.filterResponseData` in the Handoff's own tab, for `https://www.epicgames.com/id/api/redirect*` only, bytes passed through unchanged (`handoff.js`) | Same | Not stored or logged |
| GOG and Amazon Games landing URL with its auth code parameter | `tab.url` of the Handoff's own tab | Same | Not stored or logged |
| Whether the active page is a Nexorious | Popup reads `<meta name="application-name">` of the active tab via `activeTab` + `scripting` (`popup.js`) | Nowhere | Not stored |
| Paired origins (scheme, host, port) | Typed by the user or taken from the active tab when the user pairs | Nowhere | `storage.local` until unpaired or uninstalled |
| A pending Pairing request (origin) | Popup | Nowhere | `storage.session`, in memory only |

- The console logs the Handoff id, the Storefront name, the asking origin, events and the length
  of the sign-in, never the value (`handoff.js` `log`, `end`, `readBody`) **[code]**.
- The helper makes no `fetch`/XHR of its own; the only network traffic it causes is the
  Storefront tab it opens, which the browser loads as usual **[code]**.
- The developer runs no server and receives nothing; there is no analytics **[code]**.
- A Handoff starts only after the user clicks **Allow** in the helper's own approval window, which
  names the Storefront and the asking origin; the first Handoff per Storefront also asks for that
  Storefront's host permission (`approval.js`, `handoff.js`) **[code]**.
- In Firefox the Storefront tab opens in the requesting tab's container, and the cookies are read
  from that container's store only **[code]**.
- Unpairing removes the Pairing, the content script registration and the host permission for the
  paired host; Storefront host permissions stay until the user removes them in the browser
  (`pairing.js`) **[code]**.
- `storage.local` is cleared when the extension is uninstalled, and `storage.session` is "stored
  in memory ... and not persisted to disk" **[doc]**
  ([MDN storage.local](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/storage/local),
  [MDN storage.session](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/storage/session)).
- Manifests: `activeTab`, `cookies`, `scripting`, `storage`; Firefox adds `webRequest`,
  `webRequestBlocking`, `webRequestFilterResponse`; `optional_host_permissions` `http://*/*` and
  `https://*/*`; `incognito: not_allowed`; Chrome `minimum_chrome_version` 120; Firefox
  `strict_min_version` 140 (Android 142) and `data_collection_permissions.required:
  ["authenticationInfo"]` **[code]**.

## Chrome Web Store

### Does the helper "handle user data"?

Yes. The FAQ defines "handle" as "collecting, transmitting, using, or sharing user data", and its
examples include "data in a website's browser storage (like cookies)" **[doc]**. User data
includes "Authentication information (such as logins, password, and authentication cookies)"
and "Website content and resources" **[doc]**
([User Data FAQ](https://developer.chrome.com/docs/webstore/program-policies/user-data-faq)).
Local-only handling counts: "Extensions are required to disclose how they handle user data, even
when data is processed or stored locally on a user's device and is not transmitted to external
servers or third parties" (FAQ 3) **[doc]**.

### Privacy policy

- "If your Product handles any user data, then you must post an accurate and up to date privacy
  policy. The privacy policy must, together with any in-Product disclosures, comprehensively
  disclose: How your Product collects, uses and shares user data; All parties the user data will
  be shared with. You must make the policy accessible by providing a link in the designated Chrome
  Web Store Developer Dashboard field." **[doc]**
  ([Privacy Policies](https://developer.chrome.com/docs/webstore/program-policies/privacy)).
- Local-only products still need one, but it "may not need to be long or complicated. It just
  needs to describe how the Product collects, uses, and shares user data" (FAQ 14) **[doc]**.
- FAQ 7 suggests: what you collect (including what you get "via the permissions API"), how you
  use it, what you share; and says policies "frequently address" security practices, how users
  "access, change, or delete their data", and retention **[doc]**.
- Violation "Purple Lithium" is a missing policy, a policy "in the description" instead of the
  designated field, a URL that is "not working" or "not accessible", "not leading to privacy
  policy", or a policy that "does not talk about user data collection, usage, handling or sharing"
  **[doc]** ([Troubleshooting](https://developer.chrome.com/docs/webstore/troubleshooting)).
- Discrepancies between the dashboard disclosures, the privacy policy and the item's behaviour
  are a violation that "can result in the suspension of all the items owned by the publisher"
  (FAQ "Simplifying privacy practices" 3) **[doc]**. "Purple Argon" is the matching violation
  for checkboxes that miss a category the code collects or transmits **[doc]**.
- No Chrome source says where the policy may be hosted. A GitHub `blob` URL on `main` is public,
  works and leads to the policy, which is what Purple Lithium checks **[inferred]**.

### Limited Use and its statement

- The rules: use data only for the disclosed single purpose; transfer only when necessary for
  it, for law, against abuse, or in a merger with consent; no human reading except with consent,
  for security, for law, or aggregated; no sale, ads, credit or lending use **[doc]**
  ([Limited Use](https://developer.chrome.com/docs/webstore/program-policies/limited-use)).
- The statement: "An affirmative statement that your use of the data complies with the Limited
  Use restrictions must be disclosed on a website belonging to your extension; for example, a link
  on a homepage to a dedicated page or privacy policy noting: 'The use of information received
  from Google APIs will adhere to the Chrome Web Store User Data Policy, including the Limited Use
  requirements.'" **[doc]** (same page).
- Where and in whose words: "All extensions that request user data must show a Limited Use
  disclosure on your project's homepage or on a page one click away from the homepage; for
  example, in your privacy policy. This Limited Use disclosure should be written by you, the
  developer, and should clearly describe the app's compliance with the Chrome Web Store User Data
  Policy, including the Limited Use requirements." **[doc]**
  ([User Data FAQ, Limited uses 1](https://developer.chrome.com/docs/webstore/program-policies/user-data-faq#1_what_disclosures_do_i_need_to_display_on_my_project_home_page)).
- So the wording is ours; the example is only an example and its "Google APIs" does not apply. A
  fitting sentence: "The Nexorious Browser helper's use of the information it handles complies
  with the Chrome Web Store User Data Policy, including the Limited Use requirements."
  **[inferred]** Keeping the policy's key phrase ("Chrome Web Store User Data Policy, including the
  Limited Use requirements") verbatim makes it easy for a reviewer to find **[inferred]**.
- "Homepage" is the listing's Homepage URL field ("This site should contain information about
  your extension") **[doc]**
  ([Complete your listing](https://developer.chrome.com/docs/webstore/cws-dashboard-listing)).
  If the Homepage URL is the user guide's Browser helper section or the repo, and that page links
  the privacy text, the statement is one click away **[inferred]**.

### Prominent disclosure and consent

- Policy: "If your Product handles any user data, then prior to installation, it must:
  Prominently disclose what user data will be collected and how it will be used. Obtain the user's
  affirmative and informed consent for such use." **[doc]**
  ([Disclosure Requirements](https://developer.chrome.com/docs/webstore/program-policies/disclosure-requirements)).
- FAQ 10 says the opposite about where: the disclosure "must not be located only in a privacy
  policy", consent requires "a specific action clearly agreeing to the disclosure before collecting
  or handling user data", and it "must occur within the Product's user interface. Disclosures in
  the Chrome Web Store description or inline installation page do not satisfy this requirement."
  **[doc]**
- The troubleshooting entry "Purple Nickel" says: "Prominent disclosure of data collection in the
  extension's Chrome Web Store listing is sufficient", and in-product collection not in the listing
  is allowed if consistent with the single purpose, "the user is informed of the data collection
  before it begins, and the user consents" **[doc]**.
- The approval window says "This Nexorious asks for your $STOREFRONT$ sign-in:", names the asking
  origin, explains that the helper opens the Storefront and "hands the sign-in to this Nexorious",
  and acts only on **Allow** **[code]** (`_locales/en/messages.json`, `approval.html`). That is an
  in-product disclosure naming the data, its use and recipient, with a specific affirmative action
  before any read, so it should satisfy FAQ 10 **[inferred]**. Saying the same in the first lines
  of the store description covers the "prior to installation" and Purple Nickel readings
  **[inferred]**.

### Secure handling and `http://` Pairings

- "If your product collects any user data, it must handle the user data securely, including
  transmitting it via modern cryptography. ... Keep authentication information secure. Don't
  publicly disclose authentication information." **[doc]**
  ([Handling Requirements](https://developer.chrome.com/docs/webstore/program-policies/data-handling)).
- FAQ 9: "Extensions must transmit user data over a secure connection (e.g. HTTPS, WSS) and stored
  at rest using a strong encryption method such as RSA or AES." FAQ 8 says the minimum is
  "encrypting transmissions of all user data" **[doc]**.
- Purple Copper: "Don't transmit user data over HTTP." **[doc]**
- The helper stores no sign-in at rest **[code]**, so the at-rest rule has nothing to apply to.
  The helper does not transmit over a network: it posts to a page in the same browser **[code]**.
  The Nexorious page then sends it to its server, over HTTP if the Pairing is `http://`. Whether a
  reviewer counts that as the helper transmitting over HTTP is not answered by any source
  **[inferred]**.

### FAQ 15: clients of user-specified servers

- "When the Product is a client for an internet protocol with user-specified servers, like an FTP
  or IRC client, the Limited Use section does not apply to the Product's collection of data for,
  or transmission of data with, the user-specified server. For example, if an FTP client only
  connects to user-specified servers and does not send any data to servers specified by the
  developer, the policy would not require the developer to post a privacy policy or transmit the
  data securely ... The User Data Policy still applies, however, to user data handled for other
  purposes." **[doc]**
- The helper is not a protocol client, and it reads its data from developer-chosen Storefront
  sites (Humble Bundle, Sony, Epic, GOG, Amazon), not from the user's server. Only the delivery to
  the user's Nexorious resembles FAQ 15. So FAQ 15 does not remove the privacy policy, the
  disclosures or Limited Use **[inferred]**. It is the best argument available if a reviewer
  objects to `http://` Pairings, since the destination is user-specified **[inferred]**.

### Minimum permission

- "Request access to the narrowest permissions necessary ... If more than one permission could be
  used to implement a feature, you must request those with the least access" **[doc]**
  ([Use of Permissions](https://developer.chrome.com/docs/webstore/program-policies/permissions)).
- The policy "applies to both required and optional permissions", and developers "may use
  minimally-scoped optional permissions" **[doc]** (User Data FAQ, Minimum Permission 1-2).
- FAQ Minimum Permission 4: "you should include a list of permissions used and the reasons you
  require them in your Chrome Web Store listing or in an 'about page' in your extension" **[doc]**.
  The privacy text can be that list **[inferred]**.
- Purple Potassium on our permissions **[doc]**: `activeTab` is "NOT required" when the extension
  already has host permissions for the relevant domains; `cookies` is required "When accessing
  chrome.cookies from the extension's background context"; `storage` is required "When using the
  chrome.storage API". The helper needs `activeTab` because the popup reads an unpaired page,
  for which it has no host permission **[code]**.
- `http://*/*` and `https://*/*` as optional host permissions are as broad as patterns get. The
  helper only ever requests one exact origin pattern (the Pairing) or the five Storefront
  patterns **[code]**. The justification is that a Nexorious can live at any address; no source
  says whether that satisfies "minimally-scoped" **[inferred]**.
- The review process names "dangerous permission requests" and new developers and extensions as
  signals for closer, slower review **[doc]**
  ([Review process](https://developer.chrome.com/docs/webstore/review-process)).

### Privacy practices tab

From [Fill out the privacy fields](https://developer.chrome.com/docs/webstore/cws-dashboard-privacy)
and its screenshots **[doc]**:

- **Single purpose description**: "Fill out this field to help the reviewers understand the focus
  of your extension"; the purpose must be "narrow and easy to understand".
- **Permissions justification**: one field per permission in the manifest. The page does not
  describe host permission fields separately; I expect the optional host permissions to get one
  too **[inferred]**.
- **Remote code**: answer "No, I am not using remote code." Extensions that call remote code
  without declaring it are rejected.
- **Data usage**: "What personal and sensitive data do you plan to collect from users now or in
  the future?" with these checkboxes: Personally identifiable information; Health information;
  Financial and payment information; Authentication information ("passwords, credentials,
  security question, or personal identification number (PIN)"); Personal communications;
  Location; Web history ("The list of web pages a user has visited ..."); User activity ("network
  monitoring, clicks, mouse position, scroll, or keystroke logging"); Website content ("text,
  images, sounds, videos, or hyperlinks"). The form "will be displayed publicly on the item detail
  page".
- **Certifications** (all three must be ticked): "I do not sell user data to third parties"; "I do
  not use or transfer user data for purposes that are unrelated to my item's single purpose"; "I
  do not use or transfer user data to determine creditworthiness or for lending purposes".
- **Privacy policy**: "Add a link to the privacy policy for your extension. The policy should
  include how data is collected, used, and disclosed."
- Every item must provide these disclosures and the Limited Use certification to be published or
  updated **[doc]** (User Data FAQ, Simplifying privacy practices 1).

Mapping for the helper: **Authentication information** clearly applies (cookies and sign-in
codes) **[inferred from the FAQ's "authentication cookies"]**. Web history and User activity do
not: the helper reads only its own Storefront tab's URL and, in Chrome, uses no `webRequest`
**[code]**. Website content is arguable: the Epic code comes from a page body and the popup reads
a meta tag, but the first is authentication data and the second never leaves the device
**[inferred]**; see the open questions.

## addons.mozilla.org

### Data collection and transmission (policy section 6)

- "Add-ons must limit data transmission to what is necessary for functionality, and must use the
  data only for the purpose for which it was transmitted. For the purposes of this policy, data
  transmission refers to any data that is collected, used, transferred, shared, or handled outside
  of the add-on or the local browser." **[doc]**
  ([Add-on Policies](https://extensionworkshop.com/documentation/publish/add-on-policies/),
  updated 2026-12-01).
- 6.2: the user must get "a clear way to control the add-on's data transmission", through the
  developer's own consent experience "or by using Firefox's built in data collection and
  transmission consent experience" **[doc]**.
- 6.2.1, which applies to us (Firefox 140+ only, built-in consent): "It must accurately state the
  data collection practices in the extension manifest, including when it does not collect data, in
  line with the Firefox add-on data classification taxonomy." **[doc]** The custom consent page
  rules of 6.2.2 (unmissable tab, separate choices) apply only to add-ons that support Firefox 139
  or earlier or skip the built-in experience **[doc]**.
- 6.3: "Leaking local or user-specific information to websites or other applications ... is
  prohibited. Data from private browsing sessions must not be stored. Information that identifies
  a user across browsing sessions or containers must not be made available to web content."
  **[doc]**
- 4: "Add-ons must only request those permissions that are necessary for them to function." and
  "Add-ons must use encryption when transporting data remotely." **[doc]**

### Built-in consent and `data_collection_permissions`

From [Firefox built-in consent](https://extensionworkshop.com/documentation/develop/firefox-builtin-data-consent/)
(updated 2026-10-18) **[doc]**:

- New extensions submitted from 2025-11-03 must use it.
- `authenticationInfo`: "passwords, usernames, personal identification numbers (PINs), security
  questions, and registration information for extensions that offer account-based services";
  not eligible for implicit consent.
- `websiteContent`: "Covers anything visible on a website ... and anything embedded, such as
  cookies, audio, page headers, and request and response information"; eligible for implicit
  consent. `browsingActivity`: "specific URLs, domains, or categories of pages users view".
- Required data: "users must accept this data collection to use the extension; they cannot opt
  out", shown in the install prompt; the user can cancel the installation.
- `none`: "If your extension doesn't collect or transmit any data, you indicate that by specifying
  the none required permission".
- The page repeats that transmission is data "collected, used, transferred, shared, or handled
  outside the add-on or the local browser". MDN describes the key as "data types that the
  extension collects and transmits for storage and processing outside the extension" **[doc]**
  ([MDN browser_specific_settings](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/browser_specific_settings),
  modified 2026-10-30).

Applied to the helper:

- **Transmission: yes.** The sign-in is handed to web content outside the add-on (the Nexorious
  page), which sends it to a server outside the browser for storage. Either half meets the
  definition **[inferred]**.
- **`none` would be wrong** while the helper hands sign-ins to a page. It would be right only for
  a build that never passes data out of the add-on **[inferred]**.
- **`authenticationInfo` fits**: session cookies and authorization codes are credentials
  **[inferred]**. The taxonomy's `websiteContent` names cookies and response information
  explicitly, so a reviewer may expect it as well; no source says which one wins when data fits
  both **[inferred]**.
- **`required` is right**: handing over a sign-in is the helper's only function, so there is
  nothing to do without it, and the install prompt is then the consent **[inferred]**. `optional`
  would need a `permissions.request({ data_collection: [...] })` flow and a helper that does
  nothing until granted **[doc for the mechanism]**.
- `strict_min_version` 140 and `gecko_android` 142 are the documented way to avoid building a
  custom consent page for older Firefox **[doc]**; the manifests already do this **[code]**.

### 6.3 and containers

The helper's whole purpose is to hand user-specific information to a website, which 6.3 prohibits
as "leaking" **[doc]**. The defence is that it happens only on an explicit user command, only to
the page the user paired, only after approval, and only inside the requesting tab's container
**[code]**, so nothing crosses containers and nothing is leaked without the user's act
**[inferred]**. `incognito: not_allowed` keeps it out of private windows, so it stores nothing
from private sessions **[code]**. Expect to explain this in the reviewer notes **[inferred]**.

### Privacy policy on AMO

- The submission guide still says: "This add-on has a privacy policy: if any data is being
  transmitted from the user's device, a privacy policy explaining what is being sent and how it's
  used is required. Check this box and provide the privacy policy." **[doc]**
  ([Submitting an add-on](https://extensionworkshop.com/documentation/publish/submitting-an-add-on/),
  updated 2026-05-10).
- The policies FAQ says: "A privacy policy is no longer required to be hosted on AMO. It is
  recommended that developers provide a link to their privacy policy on their AMO listing page."
  **[doc]** ([Add-on Policies FAQ](https://extensionworkshop.com/documentation/publish/add-on-policies-faq/),
  updated 2025-08-04). The current Add-on Policies do not mention a privacy policy at all
  **[doc]**.
- The pages conflict, and the data does leave the device through the page, so provide one
  **[inferred]**. Section 1 also asks the listing to say "what information it transmits" **[doc]**.
- No source says what reviewers do with the privacy policy beyond the general rule that the add-on
  must "function only as described" **[doc]**; I assume they compare it with the code and the
  manifest declaration **[inferred]**.

### Permissions on AMO

- `cookies`, `scripting`, `storage`, `webRequest`, `webRequestBlocking` and `activeTab` trigger no
  install-time permission message in Firefox; host permissions do **[doc]**
  ([Request the right permissions](https://extensionworkshop.com/documentation/develop/request-the-right-permissions/),
  updated 2026-10-18).
- The same page recommends explaining each permission "in your extension's AMO description" and
  shows a "Permissions explained" list as the good example **[doc]**. AMO has no separate
  justification fields like Chrome's **[inferred]**: put it in the description and in Notes for
  Reviewers.
- Optional permissions can only be requested "inside the handler for a user action" **[doc]**.
  The helper requests them from the popup, the options page and the approval window's **Allow**
  **[code]**.
- `filterResponseData` needs `webRequest`, `webRequestBlocking`, host permission, and from Firefox
  110 in MV3 `webRequestFilterResponse` **[doc]**
  ([MDN filterResponseData](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/webRequest/filterResponseData)).
  So the Firefox permission list is minimal for reading Epic's JSON body **[inferred]**. The
  policies say "potentially dangerous APIs may only be used in ways that are demonstrably safe"
  **[doc]**; the listener is limited to the Handoff's tab id, `main_frame` and one URL pattern,
  and passes the bytes through **[code]**.

### Source code submission

- Source must be uploaded when the code was made with minifiers, bundlers, template engines "or
  any other custom tool that takes files, applies pre-processing, and generates file(s)" **[doc]**
  ([Source code submission](https://extensionworkshop.com/documentation/publish/source-code-submission/),
  updated 2019-06-10; it names a default reviewer environment of Ubuntu 24.04.4 and Node 24.14.0).
- Our build copies `src/` unchanged and writes `manifest.json` from `manifests/firefox.json` plus
  the `version` from `package.json` **[code]** (`extension/scripts/build.mjs`). The shipped
  JavaScript is the source, so answer "No" to the source code question **[inferred]**. Mention the
  repository and the build in Notes for Reviewers so the one generated file is not a surprise
  **[inferred]**.

### Testing information

"if an account is needed for any part of the add-on's functionality, testing credentials" must be
provided **[doc]** (Add-on Policies section 3). The helper does nothing without a Nexorious to pair
with **[code]**. Chrome's Test instructions tab is optional, "only useful if the item requires
restricted credentials" **[doc]**
([Provide test instructions](https://developer.chrome.com/docs/webstore/cws-dashboard-test-instructions)).

## Law

### GDPR

- The GDPR "does not apply to the processing of personal data by a natural person in the course
  of a purely personal or household activity", but "applies to controllers or processors which
  provide the means for processing personal data for such personal or household activities"
  **[doc]** ([GDPR Recital 18, Art. 2(2)(c)](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng)).
  Datatilsynet states the same exemption **[doc]**
  ([Hvornår gælder databeskyttelsesforordningen?](https://www.datatilsynet.dk/regler-og-vejledning/grundlaeggende-begreber/hvornaar-gaelder-databeskyttelsesforordningen)).
- A controller "determines the purposes and means of the processing of personal data" (Art. 4(7))
  **[doc]**. The Article 13 duty to inform (identity and contact, purposes and legal basis,
  recipients, retention, rights) rests on "the controller" **[doc]**.
- Recital 78 only "encourage[s]" producers of products that process personal data to take data
  protection into account so that controllers can meet their obligations **[doc]**.
- The maintainer writes software that runs on the user's device and sends nothing to the
  maintainer, and decides nothing about any particular processing, so is neither controller nor
  processor of it, and the GDPR imposes no privacy-notice duty on the maintainer for the helper
  **[inferred]**. Recital 18's last sentence targets those who "provide the means" as controllers
  or processors (for example a hosted service), which the maintainer is not **[inferred]**.
- Whoever runs a Nexorious for other people (not just themselves) may be a controller of the
  sign-ins stored there; that is the instance operator's duty, not the helper's **[inferred]**.
- A short notice with identity, contact, what happens to data, retention and how to remove it is
  still the sensible model, and Chrome's FAQ 7 asks for most of it anyway **[inferred]**.

### ePrivacy (cookies and device access)

- Art. 5(3) of Directive 2002/58/EC: storing or "gaining of access to information already stored,
  in the terminal equipment" needs consent, except "as strictly necessary in order for the
  provider of an information society service explicitly requested by the subscriber or user to
  provide the service" **[doc]**
  ([Directive 2002/58/EC, consolidated](https://eur-lex.europa.eu/eli/dir/2002/58/2009-12-19/eng)).
- EDPB Guidelines 2/2023 (v2, adopted 2024-10-07), para. 44: a local application using cookies
  "strictly inside the terminal" is not a "gaining of access ... as long as the information does
  not leave the device, but when this information or any derivation of this information is
  accessed, Article 5(3) ePD would apply" **[doc]**
  ([EDPB Guidelines 2/2023](https://www.edpb.europa.eu/system/files/documents/2024-10/edpb_guidelines_202302_technical_scope_art_53_eprivacydirective_v2_en_0.pdf)).
- The sign-in does leave the device, to the user's Nexorious. The party gaining access is the
  Nexorious operator, at the user's explicit request and after the approval window, so the
  strictly-necessary exemption and the per-Handoff consent both cover it; the maintainer gains no
  access **[inferred]**.
- In Denmark the rule is implemented by the cookie order (cookiebekendtgørelsen), supervised by
  Digitaliseringsstyrelsen **[doc]**
  ([Digitaliseringsstyrelsen, Cookievejledningen](https://digst.dk/tilsyn/sporingsteknologiomraadet/cookievejledningen/)).
  Nothing found there addresses browser extensions **[inferred]**.

### CCPA

The CCPA applies to for-profit businesses that meet a threshold such as "gross annual revenues in
excess of $25 million" or buying, receiving or selling the personal information of 50,000 or more
consumers **[doc]**
([CCPA fact sheet, California DOJ](https://oag.ca.gov/system/files/attachments/press_releases/CCPA%20Fact%20Sheet%20(00000002).pdf)).
A hobby maintainer who receives no data meets none of them **[inferred]**.

## Checklist: `docs/browser-helper-privacy.md`

### Required

- [ ] **What it reads**, per Storefront: Humble Bundle's `ory_session_*` cookie, PlayStation's
  `npsso` cookie, Epic Games Store's `authorizationCode` from the JSON page, and the GOG and
  Amazon Games landing page URL with its sign-in code. Say that a sign-in gives access to the
  Storefront account (Chrome FAQ 7, Limited Use) **[doc]**.
- [ ] **When**: only during a Handoff the user allowed in the helper's approval window, only in
  the tab the Handoff opened (and its container in Firefox).
- [ ] **Where it goes and who receives it**: only to the paired Nexorious page that asked, by
  `postMessage` to that origin; that Nexorious, run by the user or their administrator, stores it
  (encrypted, per the server's own docs). "All parties the user data will be shared with" is a
  Chrome requirement **[doc]**.
- [ ] **What it does not do**: no sign-in is stored or logged by the helper (logs carry only its
  length, the Storefront and the asking origin); no network requests of its own; no analytics; no
  data to the developer, Google, Mozilla or anyone else; no sale, ads or credit use.
- [ ] **Local-only handling** (Chrome FAQ 3): the popup reads the active tab's
  `application-name` meta tag to recognise a Nexorious; the paired origins are kept in
  `storage.local`; a pending Pairing request is kept in `storage.session` (memory only).
- [ ] **Retention and removal**: Pairings stay until unpaired or uninstalled (uninstalling clears
  them); unpairing gives back that host's permission; Storefront host permissions stay until
  removed in the browser's extension settings; the sign-in already in Nexorious is removed by
  disconnecting the Storefront there.
- [ ] **Each permission and why**, matching each manifest: `activeTab`, `cookies`, `scripting`,
  `storage`, Firefox's `webRequest`/`webRequestBlocking`/`webRequestFilterResponse` (Epic only,
  own tab, bytes unchanged), and the optional `http://*/*`/`https://*/*` (a Nexorious can live at
  any address; the helper asks only for the paired origin, and for each Storefront's hosts at its
  first Handoff). Chrome asks for this list in the listing or an about page **[doc]**.
- [ ] **Limited Use statement**, written for the helper, containing "complies with the Chrome Web
  Store User Data Policy, including the Limited Use requirements" **[doc]**.
- [ ] **Firefox data collection**: that the helper declares Authentication information as required
  data in Firefox's install prompt, and why.
- [ ] **Accurate and current**: matches code, manifests and both dashboards; a discrepancy is a
  violation **[doc]**.

### Recommended

- [ ] Who is responsible (the maintainer, by name or GitHub handle) and how to reach them
  (GitHub issues; private vulnerability reporting for security) **[inferred]**.
- [ ] HTTPS: the helper hands the sign-in to the page in the browser; a Nexorious at an `http://`
  address sends it to its server unencrypted, so use HTTPS outside a trusted LAN **[inferred]**.
- [ ] Private windows: the helper does not run there.
- [ ] That the source is open, with a link to `extension/`.
- [ ] A "last changed" date, and that changes are tracked in the repository's history.
- [ ] Plain statement that the developer is not the controller of data in anyone's Nexorious, and
  that a Nexorious run for others has its own operator **[inferred]**.

## Checklist: store dashboard and listing

### Chrome Web Store

- [ ] **Single purpose**, e.g.: "Hands a storefront sign-in from the browser to the user's own
  self-hosted Nexorious, when that Nexorious page asks and the user allows it." **[inferred]**
- [ ] **Permission justifications** **[inferred drafts]**:
  - `activeTab` + `scripting`: when the user clicks the toolbar button, read the current page's
    `application-name` meta tag to tell whether it is a Nexorious to pair with.
  - `scripting` also: register the content script on paired origins; read Epic's JSON page text in
    the Handoff's tab.
  - `cookies`: read the Humble Bundle and PlayStation session cookie in the Handoff's tab, and
    notice when sign-in sets it.
  - `storage`: keep the list of paired addresses, and a pending Pairing in session storage.
  - Optional host permissions `http://*/*`, `https://*/*`: a self-hosted Nexorious can be at any
    address, so the pattern cannot be narrowed in the manifest; at runtime the helper requests
    only the exact origin the user pairs, and each Storefront's hosts at its first Handoff.
- [ ] **Remote code**: "No, I am not using remote code." **[doc]**
- [ ] **Data usage**: tick Authentication information; decide on Website content (see open
  questions); leave the rest unticked **[inferred]**. Tick all three certifications **[doc]**.
- [ ] **Privacy policy URL**: the stable GitHub URL of `docs/browser-helper-privacy.md`, in the
  designated field, not only in the description **[doc]**.
- [ ] **Homepage URL**: a page that links the privacy text, so the Limited Use statement is one
  click away **[doc]**.
- [ ] **Description**: open with what the helper reads and where it goes, so the disclosure is
  prominent before installation **[doc for the requirement, inferred for the wording]**; list
  the permissions and reasons **[doc]**.
- [ ] **Test instructions** (optional): how to reach or run a Nexorious and pair it **[doc]**.
- [ ] Listing basics: 128x128 icon, at least one 1280x800 or 640x400 screenshot, meaningful
  description (Yellow Zinc) **[doc]**.

### addons.mozilla.org

- [ ] **Source code**: "No" (the shipped files are the sources) **[inferred]**.
- [ ] **Summary and description**: what the helper reads, where it goes, and a "Permissions
  explained" list **[doc]**.
- [ ] **Privacy policy**: tick "This add-on has a privacy policy" and provide it (or at least link
  it) **[doc, conflicting pages]**.
- [ ] **Notes for Reviewers**: how to get a Nexorious to pair (a test instance and account, or
  run instructions), which Storefronts can be tried with free accounts, why
  `webRequestBlocking`/`filterResponseData` is used and how it is limited, that the only build
  step writes `manifest.json` with the version, and the 6.3 argument **[doc for testing
  credentials, inferred for the rest]**.
- [ ] Support email or website, license (MIT per `extension/package.json`) **[doc]**.
- [ ] Manifest `data_collection_permissions` matches the privacy text **[doc]**.

## Open questions and risks

- **`websiteContent` in Firefox.** The taxonomy puts cookies and response information under
  `websiteContent`, while `authenticationInfo` is the more specific fit. Declaring only
  `authenticationInfo` may be called inaccurate under 6.2.1; adding `websiteContent` costs one
  more line in the install prompt. The GOG and Amazon value is a URL, which could also be read as
  `browsingActivity`. No source settles it **[inferred]**. The same question applies to Chrome's
  Website content checkbox.
- **`http://` Pairings.** Both stores require encrypted transmission **[doc]**. The helper's own
  hop is in-browser, and FAQ 15 exempts transmission with user-specified servers, but only for a
  protocol client **[doc]**. Options: keep and explain; warn in the approval window for an `http://`
  origin; or allow `http://` only for loopback and private addresses. Only a submission answers
  whether reviewers accept the current behaviour.
- **Broad optional host permissions.** Chrome's Minimum Permission covers optional permissions and
  asks for "minimally-scoped" ones **[doc]**. There is no narrower manifest pattern for "any
  address the user chooses", so the risk is a reviewer's reading, answered by the justification
  and the runtime behaviour **[inferred]**.
- **`cookies` and the cookie-stealer pattern.** [The earlier research](browser-extension-sign-ins.md)
  notes a cookie exporter of this shape was removed from the Chrome Web Store as malware. Expect manual review and
  "dangerous permission" signals **[doc for the signal]**; the per-Handoff approval and the
  narrow cookie names are the defence **[inferred]**.
- **Firefox `webRequestBlocking`.** It triggers no install warning **[doc]**, but blocking
  listeners get code review under "demonstrably safe" **[doc]**. Keep the listener as narrow as it
  is **[code]**.
- **AMO 6.3 "leaking ... to websites".** The helper's function is handing a sign-in to a website;
  the defence is user command, approval, a paired origin and container isolation **[inferred]**.
- **Reviewer testing.** Both stores test the add-on; without a Nexorious the helper shows only
  "how to pair". AMO requires testing credentials when an account is needed **[doc]**. Decide
  before submission whether to offer a throwaway public instance or run instructions.
- **Prominent disclosure wording conflict.** The Chrome policy says "prior to installation", FAQ 10
  says in-product and not in the description, Purple Nickel says the listing suffices **[doc]**.
  Doing both (description and approval window) covers every reading **[inferred]**.
- **Privacy URL stability.** Moving or renaming the file breaks the dashboard link, which is a
  Purple Lithium violation **[doc]**.
- **Chrome dashboard host-permission fields.** The privacy-fields page does not show how optional
  host permissions appear in the justification list **[doc gap]**.

## Sources

Last-updated dates as each page shows them (all fetched 2026-12-16).

| Source | Last updated |
|---|---|
| [Chrome Web Store Program Policies (single page)](https://developer.chrome.com/docs/webstore/program-policies/policies) | 2025-05-22 |
| [Limited Use](https://developer.chrome.com/docs/webstore/program-policies/limited-use) | 2022-11-01 |
| [Privacy Policies](https://developer.chrome.com/docs/webstore/program-policies/privacy) | 2022-11-01 |
| [Disclosure Requirements](https://developer.chrome.com/docs/webstore/program-policies/disclosure-requirements) | 2022-11-01 |
| [Handling Requirements](https://developer.chrome.com/docs/webstore/program-policies/data-handling) | 2022-11-01 |
| [Use of Permissions](https://developer.chrome.com/docs/webstore/program-policies/permissions) | 2022-11-01 |
| [User Data FAQ](https://developer.chrome.com/docs/webstore/program-policies/user-data-faq) | shows 2016-04-23, though its text mentions 2021 and later changes |
| [Fill out the privacy fields](https://developer.chrome.com/docs/webstore/cws-dashboard-privacy) | not shown |
| [Complete your listing](https://developer.chrome.com/docs/webstore/cws-dashboard-listing) | 2020-12-07 |
| [Provide test instructions](https://developer.chrome.com/docs/webstore/cws-dashboard-test-instructions) | 2025-05-16 |
| [Review process](https://developer.chrome.com/docs/webstore/review-process) | 2021-12-10 |
| [Troubleshooting violations](https://developer.chrome.com/docs/webstore/troubleshooting) | 2026-12-12 |
| [Extensions quality guidelines FAQ](https://developer.chrome.com/docs/webstore/program-policies/quality-guidelines-faq) | 2024-07-10 |
| [Add-on Policies](https://extensionworkshop.com/documentation/publish/add-on-policies/) | 2026-12-01 |
| [Add-on Policies FAQ](https://extensionworkshop.com/documentation/publish/add-on-policies-faq/) | 2025-08-04 |
| [Firefox built-in consent](https://extensionworkshop.com/documentation/develop/firefox-builtin-data-consent/) | 2026-10-18 |
| [Best practices for collecting user data consents](https://extensionworkshop.com/documentation/develop/best-practices-for-collecting-user-data-consents/) (says a privacy policy "is not required") | 2026-03-12 |
| [Request the right permissions](https://extensionworkshop.com/documentation/develop/request-the-right-permissions/) | 2026-10-18 |
| [Submitting an add-on](https://extensionworkshop.com/documentation/publish/submitting-an-add-on/) | 2026-05-10 |
| [Source code submission](https://extensionworkshop.com/documentation/publish/source-code-submission/) | 2019-06-10 |
| [MDN browser_specific_settings](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/browser_specific_settings) | 2026-10-30 |
| [MDN filterResponseData](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/webRequest/filterResponseData) | 2025-07-17 |
| [MDN storage.session](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/storage/session) | 2026-10-04 |
| [MDN storage.local](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/storage/local) | 2025-08-01 |
| [GDPR (EUR-Lex)](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng) | Regulation (EU) 2016/679 |
| [Directive 2002/58/EC consolidated (EUR-Lex)](https://eur-lex.europa.eu/eli/dir/2002/58/2009-12-19/eng) | consolidated 2009-12-19 |
| [EDPB Guidelines 2/2023 v2](https://www.edpb.europa.eu/system/files/documents/2024-10/edpb_guidelines_202302_technical_scope_art_53_eprivacydirective_v2_en_0.pdf) | adopted 2024-10-07 |
| [Datatilsynet: Hvornår gælder databeskyttelsesforordningen?](https://www.datatilsynet.dk/regler-og-vejledning/grundlaeggende-begreber/hvornaar-gaelder-databeskyttelsesforordningen) | not shown |
| [Digitaliseringsstyrelsen: Cookievejledningen](https://digst.dk/tilsyn/sporingsteknologiomraadet/cookievejledningen/) | not shown |
| [California DOJ: CCPA fact sheet](https://oag.ca.gov/system/files/attachments/press_releases/CCPA%20Fact%20Sheet%20(00000002).pdf) | not shown |
