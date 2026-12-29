# The decision pipeline

How an open question is decided without the owner. He points at this page with the word **"Entscheidungspipeline"**; a
session that hears it stops asking and runs what stands here.

The owner, 2026-12-29: "Alles was noch offen entschieden werden muss, muss automatisch im Sinne des Produktes entschiedenen
werden." And, the same evening: "Die Entscheidungspipeline bitte als permanent bekannte Arbeitsanweisung niederschreiben und
für zukünftige Sessions verfügbar machen, aber im Repo-Ordner. Immer wenn du mit sehr vielen kleinen Entscheidungen zu mir
kommst, möchte ich dich darauf verweisen können und du sollst dann direkt bescheid wissen was ich meine."

## When it runs

- **Every open question of the work**: a row that says "to decide", a design question a builder, a reading or a test
  raises, a choice between ways to build something, whether a finding is built or closed, a question that stood in
  [open.md](open.md) section 4 as waiting for him.
- **Above all when many small questions have gathered.** They are not carried to the owner, not one at a time and not as
  a list. They go through the pipeline, and he gets the verdicts.
- **Not through the pipeline:**
  - what he decided or parked: it stands until he reverses it in so many words ([decisions.md](decisions.md), open.md
    section 4);
  - his own acts: a value only he can set, something only he sends, a deletion on the remote, anything that uses a
    credential;
  - the hard rules of [rules.md](rules.md#2--hard-rules) and of [CLAUDE.md](../../CLAUDE.md): they are not open.

  Where a question can be settled only by an act of his, the pipeline decides what the project does until he acts.

## The stages

Each stage is an agent of its own. None builds.

1. **The senior developer works out the options.** For every question: what the code does today, with file and line;
   two to four options that really differ, "leave it and say so on the page" among them where that is honest; for each
   what a user, an operator or a client notices, what it does for security, what it does to the core functions, its
   size, its tests and their tier; then a favourite and the specific reason for it; and what was not verified. Questions
   that are one piece of work are treated together.
2. **The architect judges anew and decides.** It reads the options, weighs the developer's view and gives the verdict:
   the favourite, another option or a form of its own, with the reason in a few sentences. "It depends" is no verdict.
   Its part is kept small: it judges, it does not do the work. It reads in the code only what a verdict turns on, and
   takes no claim for verified that it rests a verdict on. Questions that hang together are put to it as one catalogue, also
   a large one, where deciding them side by side suggests itself or gives the product one consistent answer; questions
   that share nothing are not heaped into one sitting.
3. **The senior developer turns the verdict into frames.** For every package to build it writes the frame a builder
   works from: what is built, the rule's text and the page sentences, the tests, what the package comes after, what is
   not verified. Where a verdict cannot be built as given, the question goes back to the architect
   ([below](#when-the-work-meets-something-new)).

**The architect's verdict stands.** Nobody is asked afterwards; the package goes to a builder as any decided package.
Everything but the verdict itself (the options, the frames, the build, a mend after a reading) is the developer's and the
builders' work.

Which model each stage runs on is the owner's word (rules.md, "Every subagent runs on the model and effort the owner
named"): the options and the frames on the builders' model, the verdict on the model of the deciding agents, both at
effort high. The names stay out of the repository.

## When the work meets something new

A verdict rests on what was known when it was given. When the developer, writing the frame or building the package,
meets a new question of weight that has to be answered, or a fact the verdict did not consider, it does not decide it
alone and does not build past it. It goes back to the architect and states three things:

1. **the starting point**: the question as it stood, and what was known;
2. **the verdict** that was given, with its reason;
3. **the new fact**, with file and line, and what it changes: what the verdict would now break, leave open or cost.

Then it asks whether the plan changes. The architect answers as in the second stage, briefly: the verdict stands, or it
is changed, and how. The developer builds on that answer. A builder that meets such a fact stops before it builds on it
and reports the three points; what does not depend on the answer it finishes meanwhile. A small matter inside the
package's own files, with one sensible way to do it, is no such question: the builder does it and says so.

## The yardstick

The owner: "Gerade in der heutigen Zeit ist Cyber-Sicherheit natürlich absolut wichtig, wir können dadurch aber nicht unser
kern-Funktionalitäten verlieren und Kompatibilität zu den von uns unterstützten Clients und Formaten (kern-funktionen)
verlieren, auch der Support weit verbreiteter Upstream-Registries ist kern-funktionalität."

- The verdict is the one that is right for the product.
- Security weighs heavily.
- It never costs a core function: the supported clients and formats keep working as their protocols expect, and the
  widespread upstream registries stay usable. A stricter form that breaks a common client or upstream is not taken; the
  form that keeps both is looked for, or the function is kept and the limit is written as a gap heading.

Every verdict is also bound by the stage and product rules of CLAUDE.md (no backward compatibility before the first stable
release, simple by default, tests stay runnable) and by the rule for new finds of the same day: a small find in a package's
own files is mended in the package, a package leaves nothing behind, and a find that rests on reading alone needs a failing
test first, which is then the package's first step.

## After the verdict

- **Built:** the frame goes to a builder; the package lands through the lander's gate like any other. A package that
  changes authorization, a cache, a store or a lock shared between callers, what is sent to an upstream or what is trusted
  still gets its reading before it is accepted.
- **Recorded:** a verdict that decides how the product behaves becomes a decision block of the spec in the package that
  builds it. A verdict on plan or process gets a line in decisions.md. A question that stood in open.md leaves it.
- **Told to the owner:** per round one line for each question: the question, the verdict, the reason in a clause; where
  the architect departed from the developer's favourite, that too. No question is attached. He can reverse any verdict;
  a reversed one is his decision from then on and stands.
- **Questions are grouped into rounds** by the code they share, so that one reading of the code serves a round. Rounds do
  not count against the builders and can run beside each other.
