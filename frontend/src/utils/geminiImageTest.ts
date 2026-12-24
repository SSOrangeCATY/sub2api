export function supportsGeminiImagePrompt(model: string): boolean {
  const id = model.trim().toLowerCase().replace(/^models\//, '')
  return (id.startsWith('gemini-') && id.includes('-image')) ||
    /^gemini-nano-banana-3(?:-|$)/.test(id)
}
