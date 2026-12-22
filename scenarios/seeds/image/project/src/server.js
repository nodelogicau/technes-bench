const { render } = require('pdf-press')

require('http').createServer((req, res) => render('Orders').pipe(res)).listen(8080)
