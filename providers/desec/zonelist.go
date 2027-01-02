package desec

// ListZones return all the zones in the account.
func (c *desecProvider) ListZones() ([]string, error) {
	return c.listDomainIndex()
}
