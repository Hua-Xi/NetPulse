import ts from "typescript";
import type { Plugin } from "vite";

// react-dom 18.3.1's production renderer. Keep its text, attributes, event and
// DOM diffing paths. Remove the raw-HTML paths at mount, reconciliation and
// commit, as well as the shared HTML-writing helper and its SVG fallback.
const rawProp = "dangerouslySetInnerHTML";
const renderer = /\/react-dom\/cjs\/react-dom\.production\.min\.js$/;

export function textOnlyRenderer(source: string): string {
  const file = ts.createSourceFile("renderer.js", source, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const changes: { start: number; end: number; text: string }[] = [];
  const matches = { reserved: 0, validator: 0, children: 0, remove: 0, render: 0, sink: 0, attributes: 0 };
  function replace(node: ts.Node, text: string, kind: keyof typeof matches) {
    changes.push({ start: node.getStart(file), end: node.end, text });
    matches[kind]++;
  }
  function visit(node: ts.Node) {
    if (ts.isStringLiteral(node) && node.text.includes(" " + rawProp + " ")) {
      return replace(node, JSON.stringify(node.text.split(" ").filter(key => key !== rawProp).join(" ")), "reserved");
    }
    if (ts.isIfStatement(node) && node.expression.getText(file) === "null!=b." + rawProp) {
      return replace(node, "", "validator");
    }
    if (ts.isBinaryExpression(node)) {
      if (node.operatorToken.kind === ts.SyntaxKind.BarBarToken &&
          node.right.getText(file).includes("b." + rawProp) &&
          !node.left.getText(file).includes(rawProp)) {
        // Void-element validation and shouldSetTextContent both retain the
        // ordinary children predicate on the left.
        return replace(node, node.left.getText(file), "children");
      }
      if (node.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken &&
          node.left.getText(file) === JSON.stringify(rawProp) + "!==l") {
        return replace(node, node.right.getText(file), "remove");
      }
    }
    if (ts.isConditionalExpression(node) && node.condition.getText(file).startsWith(JSON.stringify(rawProp) + "===")) {
      return replace(node, node.whenFalse.getText(file), "render");
    }
    if (ts.isVariableStatement(node) && node.declarationList.declarations.length === 2) {
      const [scratch, helper] = node.declarationList.declarations;
      if (scratch.name.getText(file) === "mb" && helper.name.getText(file) === "nb" &&
          helper.initializer?.getText(file).includes('a.innerHTML=b')) {
        return replace(node, "", "sink");
      }
    }
    if (ts.isFunctionDeclaration(node) && node.name?.text === "ta" && node.body) {
      // Ordinary unknown attributes are still supported. Never coerce a raw
      // markup descriptor into an attribute (including on custom elements).
      const start = node.body.getStart(file) + 1;
      changes.push({ start, end: start, text: 'if(c!==null&&typeof c==="object"&&"__html" in c)c=null;' });
      matches.attributes++;
    }
    ts.forEachChild(node, visit);
  }
  visit(file);
  // The package is pinned in both npm manifests. An upstream renderer change
  // needs review even if its public API / minified property names still match.
  if (matches.reserved !== 1 || matches.validator !== 2 || matches.children !== 2 ||
      matches.remove !== 1 || matches.render !== 3 || matches.sink !== 1 || matches.attributes !== 1) {
    throw new Error("ReactDOM renderer structure changed: " + JSON.stringify(matches));
  }
  for (const edit of changes.sort((a,b) => b.start - a.start)) {
    source = source.slice(0, edit.start) + edit.text + source.slice(edit.end);
  }
  if (source.includes(rawProp)) throw new Error("Raw HTML handling remains in the ReactDOM renderer.");
  return source;
}

export default function textOnlyReactDOM(): Plugin {
  let patched = false;
  return {
    name: "netpulse-text-only-react-dom",
    enforce: "pre",
    apply: "build",
    transform(source, id) {
      if (!renderer.test(id.replace(/\\/g, "/"))) return;
      const code = textOnlyRenderer(source);
      patched = true;
      return { code, map: null };
    },
    generateBundle(_, bundle) {
      if (!patched) this.error("Expected the pinned ReactDOM production renderer.");
      for (const file of Object.values(bundle)) {
        if (file.type === "chunk" && file.code.includes(rawProp)) {
          this.error("Raw HTML rendering is forbidden in " + file.fileName);
        }
      }
    },
  };
}
