# Search

Find the repositories, packages and projects you may read from the field in the top bar.

![The opened search field before you type: places and the repositories and projects you visit most](../shots/search-open.light.png)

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
| From two characters | The best matches, grouped as **Repositories**, **Packages**, **Projects**, **Documentation** (of Ansible collections) and **Pages**, each with where it lives (`npm-vendor · web-frontend`); a group with more ends with **All … for "…"** |

Your visits stay in this browser and for your sign-in only; an entry you can no longer read is left out.

Arrow keys move, Enter opens, Escape closes the list, a second Escape empties the field. **Too many searches** asks you to wait and
says when suggestions return. The filter button at the end of the field narrows the search to **Repositories**, **Packages**,
**Projects** or **Documentation**; × on the chip returns to **All**.

## How a name is matched

Packages are found in this order, the closest first: the name equals your text, starts with it, has a word that starts with it, or
holds it (from three characters). Then come names with a word like your text (from four characters): a letter missing, one too many or
another in a longer word, as in `quadrsetup` for `QuaderSetup`. Case does not matter, also for letters such as `Ö`. A typo in a short
word may not be found.

## The results page

Enter without a chosen entry opens **Search** in the area you work in: the tabs **Repositories**, **Packages**, **Projects** and
**Documentation**, 25 rows at a time with **Load more**. A package or an entry of documentation says **Where** it is as
`<project>/<repository>`, each part a link.

## For administrators

**Who:** administrators of the installation

The list also shows the pages of the admin area, users and groups, last and marked **Admin area**. Only such an entry opens the admin
area; Enter and the results page stay where you work. The system repositories `scanner-trivy` and `clamav` of the project Upstream
show with the badge **System**; no client can use them ([The project Upstream](../use/repositories.md#the-project-upstream)).
