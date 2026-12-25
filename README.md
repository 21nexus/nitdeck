<img src="images/logo.svg" width="72" alt="Nitdeck logo">

# Nitdeck

I have an OLED monitor. I didn't want burn-in, I was tired of opening the monitor menu every time I switched games, and my headphone EQ lived in yet another program. So I put all of that in one app.

It runs on Windows 10 and 11. One exe, nothing to install. The app is in English and Turkish.

![Color page](images/color.png)

## What it does

To protect the panel it can dim the taskbar, turn down bright areas that haven't moved for a while and darken the screen when you walk away. Each one has its own switch.

For color there are ten looks to start from, and sliders if you don't like any of them. You can also give a game its own mode. It switches when the game opens and goes back when you close it. It can change the resolution and refresh rate too.

For sound you pick your headphones from a list of about 6,000 models, and Nitdeck sets up a correction from measurements of that model. Then you can add a footstep or a music profile on top. This part needs [Equalizer APO](https://sourceforge.net/projects/equalizerapo/).

There's a crosshair as well.

It isn't made for one monitor. Dimming and color happen in Windows, so they work on any OLED. Brightness and contrast go through DDC/CI, which most monitors have, but you may need to turn it on in the monitor menu. A few extra settings only show up on Samsung monitors. The only OLED I can test on is a G61SD, so if something is wrong on yours, please open an issue.

![Screen care page](images/screen-care.png)

These were taken in test mode with a fake monitor, so some of the numbers aren't real.

## Download

Get `Nitdeck.exe` from the [latest release](https://github.com/21nexus/nitdeck/releases/latest) and run it. It isn't signed yet, so Windows may warn you the first time. If Smart App Control is on, Windows blocks it completely and has no option to allow a single app. Don't turn that protection off just for Nitdeck. I'm working on a signed version.

You can also build it yourself with Go 1.22 or newer:

```
go build -trimpath -ldflags "-H windowsgui -w" -o Nitdeck.exe .
```

To run the tests: `go test -tags sim ./...`

Shortcuts, the Equalizer APO setup and everything else are in the [guide](GUIDE.md).

## Can I get banned for this?

I can't promise you won't, and neither can anyone else. Nitdeck doesn't touch the files or memory of a game. While a protected game that it knows is running, it draws nothing on the screen and turns its color filter off.

When Rust starts, Nitdeck closes completely, and there's no setting to change that. The developers of Rust don't allow tools that brighten the dark, and color settings end up doing the same thing.

Night vision (F8) changes the color curve of the graphics card. Read the rules of your game before using it in anything competitive.

## What does it send over the internet?

Nothing about you. At most once a day it asks GitHub if there's a new version, and you can turn that off in Settings. Your settings stay in `%APPDATA%\Nitdeck`. More in the [privacy page](PRIVACY.md).

## License

[MIT](LICENSE). The headphone data comes from [AutoEq](https://github.com/jaakkopasanen/AutoEq), and its license is in the [licenses](licenses) folder. I'm not connected to any of the brands mentioned here.
