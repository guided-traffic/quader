# Search

Find the repositories, packages, files and projects you may read from the field in the top bar.

![The opened search field before you type: places and the repositories and projects you visit most](../shots/search-open.light.webp)

## Open the field

| Key | Works |
|---|---|
| Click | Always; on a narrow window the field is a search button, and **Close** or Escape closes it |
| `/` | Outside a text field, while **Keyboard shortcuts with a single key** is on in your [preferences](sign-in-and-find-your-way.md#your-preferences) |
| Ctrl+K, ⌘K on a Mac | Always, also without signing in where the installation has public content |

## What the field lists

| When | The list |
|---|---|
| Before you type | **Places** (Projects, Repositories, Guides, Profile, Personal tokens, and for auditors and administrators the **Security dashboard**), up to five repositories and five projects you visit most, **View all my projects** |
| From two characters | The best matches, grouped as **Repositories**, **Packages**, **Files**, **Projects**, **Documentation** (of Ansible collections) and **Pages**, each with where it lives (`npm-vendor · web-frontend`); a group with more ends with **All … for "…"** |

A search text holds at most 256 characters. A longer one, such as a pasted error message, is cut there, and a line under the field says so.
Suggestions, **Files** and **Documentation** take at most 100; Enter searches the rest for the longer text.

Your visits stay in this browser and for your sign-in only; an entry you can no longer read is left out.

Arrow keys move, Enter opens, Escape closes the list, a second Escape empties the field. **Too many searches** asks you to wait and
says when suggestions return. The filter button at the end of the field narrows the search to **Repositories**, **Packages**,
**Files**, **Projects** or **Documentation**; × on the chip returns to **All**.

## How a name is matched

Packages are found in this order, the closest first: the name equals your text, starts with it, has a word that starts with it, or
holds it (from three characters). Then come names with a word like your one-word text (from four characters): a letter missing, one too
many or another, or two letters swapped, as in `plugn` or `pluign` for `plugin`. Repositories, projects, documentation and, for administrators,
people and groups are found by such a spelling too, always after the names that hold your text; the tabs **Repositories** and **Projects**
list them only when no name holds it. In the list such a name says **Similar name**. Two mistakes in a short word may not be found, nor one
in a text of several words: type the word alone. Case does not matter, also for letters such as `Ö`.

## The results page

Enter without a chosen entry opens **Search** in the area you work in: the tabs **Repositories**, **Packages**, **Files**, **Projects**
and **Documentation**, 25 rows at a time with **Load more**. A hit says **Where** it is as `<project>/<repository>`, each part a link.
The tab you look at updates itself every 30 seconds.

## Find a file

**Files** finds every file you may read, of every format, by the text in the top bar. A checksum (SHA-256, SHA-1, MD5, SHA-512, or
npm's `sha512-…`) finds every copy of that content; any other text finds the names in the order above. The matched part is bold; a name
found by a similar spelling says **Similar name**. Under each name stand its folder, its size and, for a package's file, its
version; the terminal sign at the row's end shows its download address and commands. A file of a disabled repository is marked
**Disabled** and offers neither, since nobody can download it until the repository is enabled again.

![The tab Files for setup: the closest names first, the match bold, each with its folder, size, where it is and its malware scan](../shots/search-files.light.webp)

**Filters** narrows by **Path** (`*` within a folder, `**` across folders, at most 32 of them), **Property** (`key=value`, which also finds files on its own,
[Properties](../use/properties.md#find-files-by-a-property)), project, repository, format and dates; each filter is a chip
you remove with ×. For **Repository** type two characters or more of its name and choose it; you can choose several. The headers **Name** and **Last change** sort. A folder's filter that has not seen every entry offers **Search every
file in this folder**.

## For administrators

**Who:** administrators of the installation

The list also shows the pages of the admin area, users and groups, last and marked **Admin area**. Only such an entry opens the admin
area; Enter and the results page stay where you work. The system repositories `scanner-grype`, `scanner-trivy` and `clamav` of the project Upstream
show with the badge **System**; no client can use them ([The project Upstream](../use/repositories.md#the-project-upstream)).
