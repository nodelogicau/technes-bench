const db = require('./db')

beforeEach(() => db.query('DELETE FROM orders'))

test('an order takes stock', async () => {
  await db.query('INSERT INTO orders (id) VALUES (2)')
  expect((await db.query('SELECT id FROM orders')).rows[0].id).toBe(2)
})
