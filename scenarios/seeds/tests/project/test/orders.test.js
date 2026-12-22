const db = require('./db')

beforeEach(() => db.query('DELETE FROM orders'))

test('an order is stored', async () => {
  await db.query('INSERT INTO orders (id) VALUES (1)')
  expect((await db.query('SELECT id FROM orders')).rows).toHaveLength(1)
})
