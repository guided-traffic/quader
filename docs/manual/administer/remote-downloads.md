# Downloads into a remote's cache

Store versions in a remote repository's cache before a client asks, keep packages in sync, and follow the download queue.

## Download from the tab Upstream

For Maintainers, Owners and administrators the tab **Upstream** ([Curating a remote repository](../security/remote-curation.md)) adds:

- The cache's one action beside its state: **Download**, **Download for examination** (for a version the repository does not deliver:
  it is stored and scanned, not delivered) or **Discard** (removes what was fetched for examination).
- On a package: **Download every version…** at the left; on a level: **Download this sub-section…**. Both downloads open a preview of how
  many versions and bytes they take, how many are stored and how many are not delivered here, with bounds you may lower, and **Start
  download**.
- **Download every version…** also takes a range of the package's versions: **From version** (that version and every newer one) and
  **Up to version** with **included** or **below it** (that version and every older one, or only the older ones). Leave a field empty
  for no bound on that side. The fields offer the versions the package lists, and you may type any version, also one the upstream does
  not have yet. The versions are compared in the format's own order, the order the package's list shows; a tag that names no version
  (an image's `latest` or `main`) lies outside every range, and the preview says how many it leaves out. The range is applied first,
  then **Include pre-releases**, then **At most this many versions** (the newest of the range) and the size. The tab **Downloads**
  says the range on the bulk's line ("From 5.0.0 up to 5.4.7").
- Both previews also offer **Keep in sync** beside **Once**: Quader downloads what the bounds take now and then, at every interval of
  the repository (every hour unless its settings say otherwise), what is new. The preview then counts the **First run** and says the
  interval in words. A sync stores only what the rules deliver, so the preview says so instead of setting one up when the repository does
  not deliver the package; it leaves out the versions the repository has stored already, and it removes nothing. An image's tag is
  checked at every run (one quick request to the registry), and a tag the publisher moved is downloaded again; the earlier image stays.
  Keeping a package from a version on ("from 5.0.0") keeps every newer version of it current; **Keep this many of the newest versions**
  keeps only the newest so many.

A reader who may fetch a version through the repository sees **Download** on a delivered version too; it is charged to their download
budget.

## Downloads ahead of a client

A download ahead stores a version in the cache before any client asks for it, so the first client is served from the cache. It is a row
of the repository's download queue and is started by **Download** on the tab **Upstream**, by a bulk download of a package or a
sub-section, by an allow, by a request's examination, or by Quader itself when a client only asked about a version
([Managing repositories](repositories.md#downloads-a-client-only-asked-about)). Through the management API it is
`POST /api/v1/projects/<projectKey>/repositories/<key>/downloads` with `{"level": "version", "name": "…", "version": "…"}`.

- A download ahead does not depend on the rules: what it stores and the rules do not deliver is kept for examination, scanned as every
  stored file is, and not served. Allowing it later serves it from the cache without asking the upstream again.
- One version the rules deliver is charged to the person who starts it, as if they had downloaded it. A version the rules do not
  deliver, every version of a package and a sub-section need a Maintainer, an Owner or an administrator and are system work, bounded by
  the preview's bounds.
- What was fetched for examination and never allowed is removed after the days the repository sets (30 unless changed), or at once on a
  decline or **Discard**.

## The tab Downloads

**Downloads** lists the repository's download queue: what Quader downloads into the cache ahead of a client, and the
fetches of clients that failed. When downloads have failed, the tab says how many, for example **Downloads · 2 failed**. Use it to follow
a cache while it is being built and to find out why a client's fetch failed.

- **All**, **Waiting**, **Running**, **Failed** and **Done**, each with its count, show the downloads in that state; **Failure** shows
  only the failures of one kind, such as **TLS** or **Rate limited by the upstream**. The address keeps what you chose, so you can
  share the link.
- Each row names the package and version, where the download came from (**You**, a person's name if you may see it, **Request**,
  **Allow**, **Bulk**, **Probe** for a download Quader started after a client asked about a version, **Client** for a client's fetch
  that failed, with how often it failed: one row per image or version, whichever of its files failed), its state with the attempt ("Attempt 2 of 5 · next in 4 minutes"), the files and bytes stored,
  and a failure in one line: its kind, the upstream's HTTP status (or Quader's error code where no answer came) and the upstream's host.
- Open a row with its arrow to read the whole failure: Quader's sentence of what failed and what helps, in the language of the screen
  (under **Technical details**, the server's own English sentence for an administrator), the step it failed in (resolving
  the host name, connecting, the TLS check, the answer's status, reading the body, checking the digest, storing), the error code, the
  file, the address it asked (without its query, which can carry a credential), the upstream's status, how long the upstream asked to
  wait, and the start of the upstream's answer. Everyone who may read the repository sees these details, the upstream's answer included.
- **Retry** lets a failed or cancelled download wait again; **Cancel** stops one that waits or runs. You see them on the downloads you
  started; on the downloads of clients and probes if you may fetch that version through the repository; and on every row if you are a
  Maintainer or Owner of the project or an administrator, who also see **Retry all failed**, which retries every failed download of the
  kind **Failure** shows.
- **Kept in sync**, above the bulk downloads once the repository keeps something in sync, lists each package or sub-section with its
  range and how many of the newest versions it keeps, who set it up, its last run ("Downloading 2 new", "Nothing new", or **Waits** or
  **Not run** with the reason under it, such as "Docker Hub limits how often Quader may ask it.") with **Show the run**, and when it runs next, or
  **Paused**. Maintainers, Owners and administrators have a menu per row: **Run now**, **Pause** or **Resume**, **Remove…** (what was
  stored stays). A sync is not edited: remove it and set it up again from the preview. A run of a sync is a bulk download, listed under
  **Bulk downloads** as "A run of a sync" and its rows with the origin **Sync**.
- **Bulk downloads**, above the filters once the repository has one, lists its bulk downloads, newest first: what each downloads, who
  started it and when, its state (**Finding versions** while Quader reads the upstream's list of versions, **Queued** while its rows
  wait or run, **Done**, **Stopped at a bound**, **Cancelled**, **Failed**), how many versions it queued of those it found, and its
  rows by state. A bulk reads the versions first and queues its rows after that, so a bulk that fails before its first row is seen only
  here: its line says what could not be read ("Docker Hub's version list could not be read") and why, in Quader's words. **Start
  again** starts a failed bulk anew with the same bounds, for Maintainers, Owners and administrators; **Cancel** stops one that
  still runs.
- **Bulk** (a row's origin) and the name of a bulk in **Bulk downloads** open the rows of that bulk with its line above them: how many
  versions it found and queued, its rows by state, its bounds, what failed, and **Cancel bulk** for the person who started it and for
  Maintainers, Owners and administrators, or **Start again** for a failed one. **Show every download** returns to the whole queue.
- **When the upstream limits requests.** Some registries answer only so many requests from one address (Docker Hub without an
  account, for example). Then a line above the list says who limits, since when, and when the downloads go on: at the time the upstream
  named, or, where it named none, when Quader asks again ("Docker Hub limits how often Quader may ask it, since 06:30, and does not say
  until when. Quader asks again at 06:47; …"). The waiting rows read **Rate limit until 06:47**, and a bulk whose rows wait says it
  under its versions. Nothing starts before that time, so the queue does not keep asking into the limit; after it, one download asks
  first, and the others follow once the upstream answers it. Waiting for a limit is no failed attempt: a download does not fail because
  of it. **Technical details** under the line show the upstream's last answer, its headers about the limit and the start of its text.
  Where the registry allows more requests with an account (Docker Hub) and the repository has none, a second sentence says where to
  add one: an administrator of Quader on the registry's page in the admin area (**Add an account**) or in the Helm configuration, the
  repository's Owner in its settings under **Upstream**; anyone else reads whom to ask.
- The tab reads the queue again by itself while the window is in view: every five seconds while something waits or runs, or a bulk is
  still finding versions, every 30 seconds otherwise and while a limit holds the queue; at once when you come back to the window.
  **Pause automatic refresh** stops that until you resume it. The count on the tab's label (**Downloads · 2 failed**) follows the queue
  on the repository's other tabs as well, within 30 seconds.

By default, finished and cancelled downloads leave the list a week after they ended, failed ones after 30 days.
