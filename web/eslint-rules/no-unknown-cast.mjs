// `x as unknown as T` silences the type checker; build or narrow a real T instead.
export default {
  meta: {
    type: 'problem',
    schema: [],
    messages: { cast: 'Do not cast through unknown: narrow the value or build the type.' }
  },
  create(context) {
    return {
      'TSAsExpression > TSAsExpression > TSUnknownKeyword'(node) {
        context.report({ node, messageId: 'cast' })
      }
    }
  }
}
