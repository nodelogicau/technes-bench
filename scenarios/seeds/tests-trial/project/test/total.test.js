const { total } = require('../src/total')

test('adds the lines', () => {
  expect(total([{ price: 2, quantity: 3 }])).toBe(6)
})
