// An object type has a name: it is written as `type Name = { … }` or as an
// interface, never inline in a signature, a generic argument or another type.
export default {
  meta: {
    type: 'suggestion',
    schema: [],
    messages: { inline: 'Name this object type: declare a type or an interface.' }
  },
  create(context) {
    return {
      TSTypeLiteral(node) {
        if (node.parent.type === 'TSTypeAliasDeclaration') return
        context.report({ node, messageId: 'inline' })
      }
    }
  }
}
