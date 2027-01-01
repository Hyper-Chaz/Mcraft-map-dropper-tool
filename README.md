<p align="center"><img src="docs/mapdrop.png" width="300" alt="MapDrop"></p>

# MapDrop

**Put castles, downloaded maps and your own designs into a Minecraft Bedrock world on your console, from an Android phone.**

<p align="center"><a href="https://github.com/Hyper-Chaz/Mcraft-map-dropper-tool/raw/main/download/MapDrop.apk"><img src="docs/download.png" width="300" alt="Download MapDrop for Android"></a><br>Version 0.18.0, for Android 8 or newer</p>

Open a world on the console, and MapDrop joins it over your home Wi-Fi as a guest called **Brickie**. Brickie then builds whatever you've put on the map, block by block. No Realm, no server and no second account.

<p align="center"><img src="docs/screens.png" width="900" alt="The Live Map, the Library, finished builds with their pictures, and a photo turned into blocks"></p>

## What's new

**0.18: merge two maps**

- **Overlap two maps and make them one.** The land, trees and paths run from one into the other, with no wall where they meet.
- **Drag the join wherever you want it.** It goes round buildings, and you can change it or split the maps again later.
- **Walk round any build in 3D** before it goes up.

**0.17: draw it**

<p align="center"><img src="docs/draw.jpg" width="900" alt="Four lines drawn on natural land: a red roller coaster, a cobbled road on a viaduct with a tunnel, a castle wall with towers, and a river"></p>

- **Draw a line on the Live Map with your finger** and it becomes a road, a river, a wall, a railway or a roller coaster.
- **It fits the land.** Bends are smoothed, nearly straight and diagonal parts are lined up with the blocks (or not, with Snap off), slopes are kept gentle, and bridges and tunnels go in where they're needed. See it on the map and in 3D before Brickie builds it.
- **Every line can be undone,** trees and all.
- **It works without joining too.** Draw on your planned map, and Brickie builds it when you're ready.

**0.16: players, hills and a new look**

<p align="center"><img src="docs/players.jpg" width="900" alt="The players in a world, one player's character in 3D with their armour, what they carry, and enchanting an axe"></p>

- **Players:** see everyone's character in 3D, what they wear and hold, their level and what's in their backpack. Give, take away, enchant, teleport or heal, for one player or everyone.
- **Normal, hilly worlds:** each build sits on the ground where you put it. MapDrop warns you about steep or wet spots and can find flatter ground nearby.
- **Turn a photo into blocks,** as a wall or a floor. See-through and checkerboard backgrounds are left out, so an icon or character stands by itself.
- **Backup and restore** everything in one file, and update MapDrop from inside the app.
- **A brighter look** with five tabs, pictures of your builds and faces on the map.

**0.15: maps that land smoothly**

<p align="center"><img src="docs/smooth.jpg" width="900" alt="Three screens: a map's ground level set for you, a plain warning when it is lifted 3 blocks, and a question before a cottage is built through a castle"></p>

- **No more maps on a square of earth.** Your land slopes to meet a map where its own land really ends, up to 1,024 blocks across.
- **Ground level is set for you.** If you change it, MapDrop says in plain words what that does, and can put it back.
- **Builds can't ruin each other.** MapDrop shows overlaps in red, asks before it replaces anything, and can move a build clear.
- **New in 0.15.1:** a fix for signs that stayed blank, one tap to update a map you've already built, and a quieter chat.

**0.14: maps that go underground**

<p align="center"><img src="docs/ground.jpg" width="900" alt="A map cut through from the side with a line to drag to its ground level, a warning that it goes deeper than the world, and the library search"></p>

- **Tunnels, cuttings and cellars are dug out** as they are in the map, and **Dig it out** clears them in maps you've already built.
- **See any map from the side**, cut through, with its tunnels and cellars.
- **Too shallow?** MapDrop says so before it builds, and can raise the map on a hill so everything fits.
- **Much less waiting before a build**, above all for very big maps.

**0.13: Undo, and nothing cleared by surprise**

- **Undo and Redo** for every build, move and removal, from a button on the Live Map.
- **MapDrop looks before it clears.** If something else stands where an old build was, it asks, and can take out only its own blocks.
- **Fill in what's missing.** If a map in your world has lost a piece, put the same map on top and MapDrop builds only the missing part.
- **Player pins** keep up with people who are far from Brickie, if the console says where they are.

**0.12: a proper welcome**

<p align="center"><img src="docs/welcome.jpg" width="900" alt="The five first-launch screens: what MapDrop does, Brickie the builder, the same Wi-Fi, opening your world, and picking a console"></p>

**0.11: natural landscapes and furnished buildings**

<p align="center"><img src="docs/land.jpg" width="900" alt="A river valley, a red canyon, karst peaks, snowy mountains, a rainforest and a volcanic island"></p>

<p align="center"><img src="docs/builds.jpg" width="900" alt="A treehouse, tavern, manor, cathedral, library, watermill, hillside burrow, station and wizard's tower"></p>

- **14 natural landscapes**, up to 2,048 by 2,048 blocks, with rivers, lakes, cliffs and forests.
- **28 more builds**, from lamps and statues to a cathedral. The ones with rooms are furnished, with space to walk about.

**0.10: tools for the world you've already got**

<p align="center"><img src="docs/tools.png" width="900" alt="A box dragged over a castle on the Live Map, the list of blocks to swap, the kits, and the Commands screen with a button of its own"></p>

- **Drag a box on the Live Map** to save that part of your world and put it back later, copy a build into your Library, level the ground, fill, swap one block for another, or clear trees. Every change can be undone.
- **Kits, places and your own buttons** for commands.

**0.9: run commands from your phone.** Pick a player, everyone, or a mob nearby, then give items, teleport, add effects, change the weather or game rules, or summon something. You can also type any command, with suggestions from the game itself.

**0.8: builds that blend in**

<p align="center"><img src="docs/blend.png" width="900" alt="The same raised castle twice: on a square block of dirt with blending off, and on a natural slope with blending on"></p>

- **Builds blend into the land.** The ground slopes up or down to meet them, and trees and plants are kept off their walls.
- **Brickie puts back what was there.** He saves your blocks before he builds, and restores them if you move or remove the build. That covers things you made by hand, and the words on signs.

The newest parts have only been tested on a simulated console, so keep a copy of your world. [Everything that's changed](CHANGELOG.md).

## What it does

- **Imports maps:** `.mcworld`, Java world `.zip`, `.mcstructure`, `.schem`, `.litematic` and `.schematic`. Java blocks are translated to Bedrock.
- **Many builds in one world:** place them side by side, move them, turn them or take them out. Only what changed is rebuilt.
- **Builds what's underground:** tunnels, cuttings and cellars are dug out. You can see any map from the side and choose where its ground goes.
- **Blends builds into the land:** the ground slopes to meet them and the land at a map's edges, and trees are kept off their walls. You can turn this off for each build.
- **Puts back what was there:** Brickie saves the blocks already in your world before he builds, and restores them if you move or remove the build.
- **Changes part of your world:** save, copy, level, fill, swap blocks or clear trees inside a box you drag on the map, with undo.
- **Ready-made builds and land:** 61 structures, 14 natural landscapes up to 2,048 by 2,048 blocks, and 20 simpler biomes.
- **Shows your live world:** see the land round Brickie on the map and in 3D, and tap a block to teleport there.
- **Shows your players:** their character, armour, level, position and what they carry. Give, take, enchant, teleport, heal and more with a tap.
- **Runs commands:** time, weather, rules and mobs, or type your own. Give kits, save places to teleport to, and keep commands as buttons.
- **Works in flat and normal worlds:** it measures the ground where each build goes.
- **Turns pictures into blocks.**
- **Keeps a backup:** one file with everything in MapDrop, to put back on this phone or a new one.
- **Design with AI:** describe a build and see it take shape, with your own Claude, OpenAI or Gemini key. You can also copy the prompt into any AI chat.
- **Look before you build:** a 3D view you can fly into, layer plans with coordinates, and an exact materials list.
- **Stops and starts:** pause, lose Wi-Fi or close the app, and it carries on from the same step.

## What works where

| Console | State |
|---|---|
| Xbox | Works. Used on a real console |
| PS5, Switch | Should work the same way, but nobody has tried them on a real console yet |

## Using it

1. On your phone, [download MapDrop.apk](https://github.com/Hyper-Chaz/Mcraft-map-dropper-tool/raw/main/download/MapDrop.apk) and open it. It needs a 64-bit phone with Android 8 or newer. If the GitHub app won't download it, open this page in your browser. Your phone will ask you to allow installs from outside the Play Store.
2. On the console, open a world in **Creative** with **cheats on**, and turn on **Visible to LAN players** in its multiplayer settings.
3. In MapDrop, tap **Find my Xbox** on the Live Map and join.
4. On the console, pause and set **Brickie** to **Operator** in the player list. This is needed every time Brickie joins.
5. Tap a tile, then **Build here**, and pick something. Tap **Build**.

**Try it in a new world first.** What you build replaces whatever is on the spot you picked. Undo brings that back, except for what was inside chests, but keep a copy of any world you care about.

## Limits

- Commands can't change a biome, so grass colour and weather stay as they are.
- Mobs, add-on blocks, command block contents, banner patterns and item enchantments aren't copied.
- When Brickie saves what was there, or an area you've picked, he can't save what's inside chests, or animals. If he can't read the land, MapDrop falls back on the ground a flat world starts with.
- A very big map takes a while. At 200 steps a second, 1,024 by 1,024 blocks takes one to three hours, and 2,048 by 2,048 takes three to nine. You can stop and carry on whenever you like.
- Building in normal, hilly worlds is new. MapDrop works out the kind of world itself, and you can change it under More, Your worlds, in the world's settings. A big, wide build on a steep slope still means a lot of digging, so pick gentle ground for those.
- Minecraft won't say what's enchanted in someone's backpack, only what they hold and wear.

## Privacy

MapDrop has no accounts, adverts or tracking. AI keys stay on your phone and are only sent to the service they belong to. To tell you about new versions, it reads one small public file from this page when you open it, and sends nothing about you. You can turn that off in More, under Options. The Library's Get more page opens other people's websites, which have their own adverts and policies.

## Building it yourself

You need Go 1.27, a JDK 17 or newer, and the Android SDK with platform 35, build-tools 35.0.0 and an NDK.

```sh
ANDROID_HOME=/path/to/sdk ./build.sh 28 0.15.1   # version code, version name
```

Without a signing key of your own, the build makes a throwaway one. Android won't install that over the copy in `download/`, so uninstall first. That also removes your saved maps.

### Where things are

- `engine/` is the Go program that does the work. It reads maps, plans commands, joins the world and serves the app's screens on `127.0.0.1`.
  - `bot.go` `plan.go` join and build. `java.go` `bedrock.go` `load.go` `structure.go` `schematic.go` `importer.go` read maps.
  - `world.go` keeps track of what's been built where. `ground.go` measures the ground. `fit.go` `rim.go` slope the land to meet a build. `clash.go` looks for builds in each other's way. `merge.go` `mergelay.go` `mergeplan.go` merge two maps into a new one, which is then built like any other. `mend.go` retries refused steps. `details.go` `hands.go` `awake.go` do signs, chests, beds and pots. `live.go` reads the world Brickie is standing in, and teleports. `commands.go` `hint.go` run commands and suggest them. `fit.go` slopes the land to meet a build and clears trees from its walls, using `plot.go` to tell trees and land from things people have built. `saved.go` keeps the blocks that were there before, and puts them back. `area.go` saves, copies and changes a box of the live world. `places.go` keeps places, kits and command buttons.
  - `design.go` `shape.go` `presets.go` `terrain.go` make the ready-made builds and land. `wild.go` `wilds.go` `flora.go` make the natural landscapes. `kit.go` is the furniture, and `gallery.go` lists the newer builds in `decor.go` `homes.go` `homes2.go` `grand.go` `grand2.go` `treehouse.go`. `ai.go` `guide.go` run the AI designer.
  - `mesh.go` `closeup.go` `inspect.go` draw the pictures. `ui/` holds the screens.
- `android/` is the app around it.
- `download/` holds the newest APK. [CHANGELOG.md](CHANGELOG.md) says what changed.
- `tools/` makes the icon, the library pictures and the block colours. `ray.c` draws the bigger pictures, and `intro.py` uses it for the first-launch screens.

### Tests

`cd engine && go test .` runs against a pretend console. It needs two things that aren't in this repository:

- `data/mojang-blocks.json`, from [Mojang/bedrock-samples](https://github.com/Mojang/bedrock-samples) (`metadata/vanilladata_modules/mojang-blocks.json`)
- `samples/`, the unpacked `prismarine-provider-anvil` package from npm

`TestPin` checks that the commands sent for known maps haven't changed. `TestQuality` walks through the ready-made builds, looking for blocked ways, dark corners and things with nothing holding them up. `hands_test.go` and `scan_test.go` use a real [dragonfly](https://github.com/df-mc/dragonfly) server and need `-tags dragon`.

When Minecraft updates, update gophertunnel, remake `engine/assets/states.txt.gz` from minecraft-data's `blockStates.json` for the new version, and rebuild.

## Licence

The code is under the [MIT licence](LICENSE): use it, change it and share it, as long as you keep the copyright notice. The MapDrop name and artwork (`art/`, `docs/` and the app icon) aren't covered by it.

## Credits

Built on [gophertunnel](https://github.com/Sandertv/gophertunnel), [go-nethernet](https://github.com/df-mc/go-nethernet) and [dragonfly](https://github.com/df-mc/dragonfly), with block data from [minecraft-data](https://github.com/PrismarineJS/minecraft-data). Full licences are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

**NOT AN OFFICIAL MINECRAFT PRODUCT. NOT APPROVED BY OR ASSOCIATED WITH MOJANG OR MICROSOFT.**
