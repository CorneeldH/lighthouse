// The lighthouse/repeated-strings rule: one message per string value that occurs at least three
// times on a counted position in one file, reported on its first occurrence. The counted
// positions are an operand of a comparison, the left operand of `in`, a key of an object
// literal, a computed member property and the test of a case. The empty string never counts.

const MIN = 3;
const COMPARISONS = new Set(["===", "!==", "==", "!="]);

// stringValue is the value of a string literal or of a template literal without expressions,
// and undefined for every other node (an identifier, a number, a call, a spread).
function stringValue(node) {
  if (!node) return undefined;
  if (node.type === "Literal" && typeof node.value === "string") return node.value;
  if (node.type === "TemplateLiteral" && node.expressions.length === 0) {
    return node.quasis[0].value.cooked ?? undefined;
  }
  return undefined;
}

export default {
  meta: { type: "suggestion", schema: [] },
  create(context) {
    const seen = new Map();
    const count = (node) => {
      const value = stringValue(node);
      if (value === undefined || value === "") return;
      const use = seen.get(value);
      if (use) use.n += 1;
      else seen.set(value, { node, n: 1 });
    };
    return {
      BinaryExpression(node) {
        if (COMPARISONS.has(node.operator)) {
          count(node.left);
          count(node.right);
        } else if (node.operator === "in") {
          count(node.left);
        }
      },
      ObjectExpression(node) {
        for (const property of node.properties) {
          if (property.type === "Property") count(property.key);
        }
      },
      MemberExpression(node) {
        if (node.computed) count(node.property);
      },
      SwitchCase(node) {
        count(node.test);
      },
      "Program:exit"() {
        for (const [value, use] of seen) {
          if (use.n >= MIN) {
            context.report({ node: use.node, message: `${JSON.stringify(value)} occurs ${use.n} times` });
          }
        }
      },
    };
  },
};
