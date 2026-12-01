import postcss from "postcss";

export function legacyTheme(css: string) {
  const normal = postcss.parse(css);
  const dark = new Map<string, string>();
  const light = new Map<string, string>();
  normal.walkRules(rule => {
    const palette = rule.selector === ":root" ? dark
      : /^:root\[data-theme=(?:"light"|'light'|light)\]$/.test(rule.selector) ? light
      : undefined;
    if (palette) rule.walkDecls(/^--/, decl => { palette.set(decl.prop, decl.value); });
  });

  function resolve(value: string, palette: Map<string, string>) {
    return value.replace(/var\(\s*(--[\w-]+)\s*\)/g, (_, name) => {
      const color = palette.get(name) ?? dark.get(name);
      if (color === undefined) throw Error("Unknown WebView CSS token: " + name);
      return color;
    });
  }

  // Use identical selectors in the older light stylesheet so its cascade matches the app theme.
  const legacyLight = normal.clone();
  legacyLight.walkDecls(decl => {
    if (decl.prop.startsWith("--")) {
      decl.remove();
    } else {
      decl.value = resolve(decl.value, light);
    }
  });
  normal.walkDecls(decl => {
    const fallback = resolve(decl.value, dark);
    if (fallback !== decl.value) decl.cloneBefore({ value: fallback });
  });
  return { normal: normal.toString(), light: legacyLight.toString() };
}
