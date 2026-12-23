const STATE_HOOKS = new Set(['useState', 'useReducer'])

/** A component or hook with much state is several of them sharing one body. */
export default {
  meta: {
    type: 'suggestion',
    docs: { description: 'Limit the state hooks of one function' },
    messages: {
      tooMany:
        '{{count}} state hooks in one function (max {{max}}). Split the component, or move related state into a hook or one reducer.'
    },
    schema: [{ type: 'integer', minimum: 0 }]
  },
  create(context) {
    const max = context.options[0] ?? 8
    const counts = []
    const enter = () => counts.push(0)
    const exit = (node) => {
      const count = counts.pop()
      if (count > max) context.report({ node, messageId: 'tooMany', data: { count, max } })
    }
    return {
      ':function': enter,
      ':function:exit': exit,
      CallExpression(node) {
        if (node.callee.type === 'Identifier' && STATE_HOOKS.has(node.callee.name) && counts.length)
          counts[counts.length - 1] += 1
      }
    }
  }
}
