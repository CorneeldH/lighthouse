export function classify(text: string): { rule: 'UI-01' | 'UI-08' | 'UI-09'; match: string }[]
declare const plugin: { rules: Record<string, unknown> }
export default plugin
