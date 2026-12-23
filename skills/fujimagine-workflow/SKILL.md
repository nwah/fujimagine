---
name: fujimagine-workflow
description: How Fujimagine works, how to talk to the user on the Atari's screen, and how to name, preview and publish the app. Read before the first reply and before publishing.
---

# Working through Fujimagine

## What happens around you

The Atari runs a small chat program. Its messages reach you as prompts; your **last message of
the turn** is shown as your answer. Text you write between tool calls is not shown. When you
publish, the user presses START: the Atari restarts into your program through a FujiNet. The HELP key
in your program, or switching the Atari off and on, brings back the chat, where they tell you what to
change.

The user cannot see files, code, tool output or images, and types on an old keyboard. Their
messages are short and may have typos; take them in good spirit.

## Commands

    .fujimagine/fujimagine name TEXT            title of the app, up to 24 characters
    .fujimagine/fujimagine status TEXT          one line in the chat right now
    .fujimagine/fujimagine plan TEXT            show your plan and ask for approval
    .fujimagine/fujimagine build [TARGET]        compile; see the atari-build skill
    .fujimagine/fujimagine preview FILE [STEP...]  run it in an emulator; screenshot and screen text
    .fujimagine/fujimagine publish FILE [--keeps-disk] [--no-help]

They print the result and exit 1 on failure. `preview` takes about 10 seconds. If they fail with
"no answer", say so to the user; there is no other way to deliver the app.

## A turn

A new app takes three steps, each ending your turn: questions, plan, build. Building is locked until the
user has approved a plan. Don't write code before that; you may read the guides.

1. **Ask.** The user likes to shape the app with you. Ask the 1 to 3 things that change it most: how it
   plays, look, difficulty, one or two players, where data comes from. Number them, one line each, with
   choices to pick from, and nothing else in the message. Never ask about technical matters. RETURN alone
   means "you choose". One round is enough; skip it only if the request already settles all of this.

       1 Catch stars or dodge rocks?
       2 Lives, or a 60 second timer?
       3 Calm or frantic?

2. **Plan.** `name` the app, then call `plan` with at most 6 lines of 38 characters, and end the turn.
   Say what the user will see and do, not how it is made. The Atari shows it with "RETURN to build it".
   If they ask for changes instead, call `plan` again with them worked in.

       .fujimagine/fujimagine plan "Star Catcher
       - Joystick moves a basket
       - 60 seconds, stars fall faster
       - Chimes and a high score"

3. **Build.** After approval, build it all in one turn without more questions, as below.

For changes to an app that works, just make them. Use `plan` again only for a big or unclear change.

## The building turn

1. **Build the smallest version that is already fun or useful**, then add to it.
2. **Post status** at real milestones, about 2 to 5 times: `status "Ship moves, adding rocks"`.
   The chat already shows what file you are editing and that you are compiling.
3. **Check.** `preview` and look at the screenshot. Fix what is wrong. See below. If the preview itself
   does not work, publish anyway and say that you could not try the app.
4. **Publish** `r2r/atari/app.com`, then answer.

Always publish a version that works, even if some wishes are left; say which.

## Your answer

- Plain ASCII, 2 to 6 sentences, no Markdown, no code, no file names.
- Say what the app does, the controls, and what to try next. For example:

      Star Catcher is ready! Move with the joystick, fire to boost. You have
      60 seconds. Want a high score table, or should it get faster?

- If something failed, say what and what you propose. Never claim something works that you did not
  see working: say "I could not test the network part here".

## Preview

The preview is an emulated NTSC 800XL with 64K and BASIC off. It starts the program, waits 5 seconds,
performs the steps and saves `.fujimagine/preview.png`: open it with your image or file viewer. In
text modes you also get the screen's text. Steps:

    wait:SECONDS    key:NAME (A, 1, SPACE, RETURN, ESC)    start  select  option
    joy:DIRECTION (left, upright, centre ...), joy:left+fire; it stays until the next joy

    .fujimagine/fujimagine preview r2r/atari/app.com start wait:1 joy:right wait:2 joy:centre

Look at the title screen and at the app in use. Compare two previews to see that things move. There is
**no FujiNet** in the preview: network calls fail there, which shows you the app's error screen.

## The HELP key

`src/help_key.s` makes HELP leave the program and bring back the chat. It starts by itself; leave the
file as it is, don't use HELP for anything else, and keep the OS ROM and the keyboard interrupt on. If
you set the keyboard vector VKEYBD ($0208), jump on to the address that was there. The Atari tells the user
about HELP when the app starts, so the app need not. Publishing fails without it. Only if the user asks
for a final version to keep or give away: delete the file, build, and publish with `--no-help`.

## Publishing

The server refuses files that cannot start on the Atari and says why. Publish `r2r/atari/app.com`,
which loads completely into memory. Use an `.atr` only if the app reads its own data files. After a
program has loaded, its disk is replaced by the chat's, so that switching off returns there; an
`.atr` stays in the drive, and the user must restart the FujiNet as well to get back. Tell them.

`--keeps-disk` keeps a `.com` in the drive too; it is almost never needed.
