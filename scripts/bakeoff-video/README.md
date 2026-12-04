# Humagen product film

The 20-second composition shows Sessions, a reply in the launch session, and the built-in agents in Workspace.
Its four source images are Chrome DevTools captures of the seeded console.
The title and image layers are editable in Remotion Studio.

From this directory, install the pinned dependencies and stage the baseline captures.

```sh
npm ci --ignore-scripts --no-audit --no-fund
mkdir -p public/baseline
cp "$BAKEOFF_BASELINE"/home-1280-light.png \
  "$BAKEOFF_BASELINE"/session-1280-dark.png \
  "$BAKEOFF_BASELINE"/settings-1280-light.png \
  "$BAKEOFF_BASELINE"/settings-agents-390-dark.png public/baseline/
```

Set `BAKEOFF_BASELINE` to the gallery's baseline directory before staging.
Install the repository's root workspace dependencies for the shared Humagen mark.
Run `npm run studio -- --no-open` to edit the timeline.
Render with the installed Chrome executable and a destination in the gallery.

```sh
npm run render -- "$BAKEOFF_OUTPUT/product.mp4" \
  --browser-executable="$CHROME_EXECUTABLE" --chrome-mode=chrome-for-testing \
  --concurrency=1 --muted --codec=h264
```

The Studio and render asset servers bind to loopback.
