exports.total = (lines) => lines.reduce((sum, l) => sum + l.price * l.quantity, 0)
