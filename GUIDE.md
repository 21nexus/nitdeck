# Guide

## Shortcuts

You can change these in Settings.

| Keys | What they do |
| --- | --- |
| Ctrl + Alt + N | Open or close the panel |
| Ctrl + Alt + PgUp, PgDn | Brightness up, down |
| Ctrl + Alt + X | Crosshair |
| Ctrl + Alt + M | Next mode |
| Ctrl + Alt + B | Black screen |
| F8 | Night vision |

## Modes and color

Hover over a mode card on the Home page and click the pencil to save your current settings to it or rename it. You can share all five modes as a code from Settings.

The looks are at the top of the Color page. Every slider is under "All color settings". Light and Tone work in every game. Saturation goes through the Windows color filter, so it turns off in protected games. Raising it affects all your screens. On NVIDIA cards, lowering it only affects the monitor you picked.

To use another resolution in a game, go to Settings, Games, "Mode per game" and pick it next to the rule. The change is temporary. If Nitdeck closes, Windows goes back to the old resolution by itself.

## Headphone EQ

You only have to do this once.

1. On the Sound page, open Setup, then download and install Equalizer APO.
2. In the list that opens, tick the devices your headphones and microphone are plugged into. Restart the PC.
3. Go back to the Headphones tab, click Change and find your model. Turn on Equalizer and pick a profile.

The headphone list is inside the app, so it works offline. If your model isn't there, nothing is corrected but the profiles still work. Changes you make by hand are saved separately for each pair of headphones.

There are three footstep profiles: Footsteps is balanced, Open field cuts wind and engines, and Maximum steps is the harshest one. "Effect strength" turns all of them up or down. Treat them as a starting point and drag the points until it sounds right to you.

If Nitdeck can't write to the Equalizer APO folder, there's a button for it in Setup.

### If the sound suddenly goes back to normal

Windows removes Equalizer APO from a device when its driver changes. The top of the Sound page then says "Headphone output: Not connected". Open the device selector in Setup and tick your device again.

If your audio interface crackles, try "Turn off USB sleep to stop crackling" in Setup.

## Rust

Nitdeck closes when Rust starts and won't open while it's running. Colors and dimming go back to normal first. Equalizer APO is a separate program, so your headphone EQ keeps working. You have to open Nitdeck again yourself when you're done playing.

## Burn-in

Color refresh on the Screen care page can help with stuck pixels and temporary shadows. It doesn't fix permanent burn-in. Use the pixel refresh in your monitor's own menu for that.

## Batteries

The bottom left corner shows wireless devices only: some mice with their own USB receiver, and Bluetooth devices that report their battery to Windows. While a protected game is running, Nitdeck doesn't ask the devices anything and keeps showing the last value.

## Removing it

Turn off "Start with Windows", quit Nitdeck and delete the exe. Your settings are in `%APPDATA%\Nitdeck`. If you used the EQ, also delete `nitdeck.txt` from the Equalizer APO config folder and the line `Include: nitdeck.txt` from `config.txt`.

## Where the data comes from

- Samsung monitor commands: [odyssey-ctl](https://github.com/deddroid/odyssey-ctl) and [Samsung-OLED-G6-Control-Center](https://github.com/lilonghui123/Samsung-OLED-G6-Control-Center)
- Headphone corrections: [AutoEq](https://github.com/jaakkopasanen/AutoEq), MIT. The search list shows who measured each model.
- Mouse battery: [HaloBattery](https://github.com/HeyOkay/HaloBattery) and [Wireless-Device-Battery-Monitor](https://github.com/r-protocol/Wireless-Device-Battery-Monitor)
- NVIDIA color functions: [nvapi-sys](https://docs.rs/nvapi-sys)
- On-screen text uses [Montserrat](https://github.com/JulietaUla/Montserrat), SIL OFL 1.1
