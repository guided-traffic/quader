# Sign in and find your way

Sign in through your organization's identity provider, find your way around the screen and set your mode, theme, language and time format.

## Sign in

Open your installation's address, for example `https://quader.example.com/`. Without a session, and where nothing is public, Quader
shows the sign-in screen with only what your administrators configured.

![The sign-in screen: the local administrator's form, a provider button and Continue without signing in](../shots/sign-in.light.webp)

| What you see | What it does |
|---|---|
| **Sign in with** and a provider | Signs you in at your identity provider and returns you to the page you wanted |
| **Currently unavailable** beside a provider | Quader cannot reach it now; try later or use another one |
| **Your session has ended.** | Your last session ended; sign in again, or continue without signing in where content is public |
| **Continue without signing in** | Opens Quader anonymously, only where some content is **Public** |
| **Local administrator** | The form of the administrator who does not sign in through OIDC, for setup and emergencies; regular users never have a password in Quader |
| **No sign-in method is configured.** | Ask your administrator |

Without signing in you see only public projects, repositories and packages, and change nothing. A package shows its README and
documentation only when the repository's wiki is public too.

### When your session ends

A session ends after a time without activity and after a maximum lifetime, by default one hour and twelve hours
([`auth.sessions`](../reference/configuration.md#auth)). Five minutes before, **Your session ends soon** names the time at the top right:
save your changes, then **Sign in again** for a new session, or **Not now**. A tab left open in view keeps your session to its maximum lifetime: lock the screen when you leave. At the end Quader shows **Your session has ended**: **Sign in again** returns you
to the same page, **Copy draft as JSON** first saves what you were editing, **Not now** closes the dialog. The page then shows only
**You are signed out.** with **Sign in again**: what the session could read does not stay on the screen.

Creating a token or another credential needs a recent sign-in: Quader asks **Confirm it is you**, and the form keeps your entries.

### If the sign-in fails

The page **Sign-in failed** names a reason; **Start the sign-in again** returns to the sign-in screen.

| Reason | What to do |
|---|---|
| `flow_expired` | The sign-in took too long or a page of it opened twice: start again |
| `browser_mismatch` | Start and finish it in the same browser and profile |
| `user_disabled`, `not_provisioned`, `not_in_allowed_group` | Your account is disabled, missing or not in an admitted group: ask an administrator |
| `email_unverified` | Verify your email address at your identity provider |
| `pending_link_unverified` | Your account waits for its first sign-in: verify your email address at your identity provider, or ask an administrator to link your account |
| `provider_unavailable` | Try again later |
| any other | Tell an administrator the code and the time |

### Sign out

User menu › **Sign out** ends this session in every tab; depending on the installation also at your identity provider. Your other
browsers stay signed in: **Settings › Sessions › End all other sessions** ends them. Ending a session there also ends a command-line login
you approved that has not received its token yet; start it again.

## The screen

![A project's screen: the top bar, the project's side bar and a repository's page](../shots/shell-project.light.webp)

| Part | What it holds |
|---|---|
| Top bar | The menu button, **Quader** (back to your projects), the [search](search.md), **Admin** for administrators, **Documentation** (the page for the screen you are on), **Assistant** once an administrator set it up ([Ask the assistant](../use/assistant.md)), the light and dark toggle, the user menu (**Settings**, **Guides**, **Language**, **Sign out**) |
| Side bar in a project | The project switcher (the project's mark and name; its level stands in the project list), **Repositories**, **Packages**, **Vulnerabilities**; for members above Reader also **Access** and **Settings** |
| Side bar elsewhere | **Your work**: **Projects**, **Repositories** of every project, **Guides**, **Recently opened** (your last five repositories in this browser); auditors and administrators also **Security audit** |
| Side bar in your settings | **User settings**: **Profile**, **Personal tokens**, **Preferences**, **Sessions**, **Usage**; **Quader** in the top bar leads back |
| Breadcrumbs | Where you are, each step a link back: **Projects › web › Repositories › npm-internal** |

The start page lists your projects, then those whose level admits you; with exactly one project it opens that one. A screen you may
read but not change names whom to ask, for example "Read only. Ask priya, an Owner of web, to change this."

The side bar is pinned on wide windows, **Collapse sidebar** hides it, and on a narrow window it opens from the menu button. Quader
remembers both, and the folded groups, in this browser.

You never reload a page: a screen that shows what changes on the server reads it again while you look at it, keeps your open rows and
your typing, and catches up when you return to its tab. A form someone else saved meanwhile shows both versions when you save.

## Your settings

User menu › **Settings** opens your user settings, a page per entry of their side bar.

## Your preferences

**Settings › Preferences**, then **Save preferences**. They follow your account to every browser.

![Settings, Preferences: the mode, the theme with the installation's default named, the language and the time format](../shots/preferences.light.webp)

| Preference | Choices |
|---|---|
| **Mode** | **Light**, **Dark** or **System** (the default: your operating system's scheme). The top bar's toggle switches the view for now and saves nothing; a reload shows your saved mode |
| **Theme** | The colours: **Cold**, **Warm** or **Default** (the preset; it names your installation's theme, Warm unless your administrator chose another). Every theme has both modes, and only the colours differ |
| **Language** | English or Deutsch; also in the user menu. It stands in the address (`/ui/en/`, `/ui/de/`); without one, Quader uses your saved choice, else your browser's, else your installation's |
| **Time format** | **With weekday** (`26.11.2026 21:39:22 (Thu.)`, the default unless your administrator chose another), **Without weekday**, **ISO 8601**, **British**, **American**, **Your language**, **Default** (your installation's). Times stand in your browser's time zone |
| **Keyboard shortcuts with a single key** | On by default; `/` opens the search |

## Your avatar

Until you upload a picture, Quader shows a robot generated for you. Under **Settings › Profile › Public avatar**, **Choose image…**
takes a PNG, JPEG or WebP image of at most 20 MiB and at least 32 by 32 pixels and opens a dialog, in which you choose the section to
show:

![The dialog Your avatar: a photo under a round frame, the zoom below it, and the avatar at the sizes it appears in](../shots/avatar-crop.light.webp)

| To | Do |
|---|---|
| Move the picture | Drag it, or use the arrow keys (with Shift in larger steps) |
| Zoom | The mouse wheel, two fingers, **Zoom**, or `+` and `-` |
| Start again | **Fit**, or `0` |

**Save** stores it. Your browser makes a large photo smaller before it sends it and leaves out what the file says beside the picture,
such as where it was taken. Quader keeps the whole picture so that **Change…** can move the section later; only you can open it, and
everyone else sees the section alone. **Remove avatar** deletes both and brings the robot back; an administrator can remove a picture too.
