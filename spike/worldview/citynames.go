package main

// The made-up half of the map: words for names, and what each kind of
// business sells, needs and supplies. Prices are in whole currency units.

var providerTrade = map[string]string{
	"gateway": "Payment gateway", "scheme": "Card scheme", "saas": "Online workspace",
	"supplier": "Sign-in service", "clinic": "Veterinary clinic",
}

var townNames = map[int]string{-5: "Fennick Point", 0: "Longmere", 1: "Ostrel Quay", 10: "Kestrel Reach"}

var streetNames = []string{"Lantern Street", "Cooper's Row", "Saltworks Road", "Plover Street", "Ropewalk", "Tern Street", "Mill Race", "Signal Street",
	"Orchard Row", "Foundry Road", "Chandler Street", "Heron Street", "Weir Road", "Almond Street", "Packhorse Lane", "Beacon Street"}

var nameHead = []string{"Brack", "Quill", "Thistle", "Ostrel", "Harrow", "Wex", "Fenni", "Lark", "Dunmar", "Copper", "Moss", "Gull", "Salt", "Penny", "Raven", "Tam",
	"Ember", "Hollin", "Juni", "Marl", "Nettle", "Oaken", "Pell", "Rook", "Sorrel", "Tarn", "Umber", "Vell", "Willow", "Yarr"}
var nameTail = []string{"fen", "combe", "mere", "wick", "holt", "by", "marrow", "gate", "mint", "den", "stead", "croft", "ley", "haven", "ridge", "well"}
var surTail = []string{"son", "man", "ford", "worth", "ell", "er", "ton", "by"}
var firstNames = []string{"Ines", "Tomas", "Priya", "Joss", "Wren", "Amara", "Felix", "Noor", "Odette", "Kit", "Mina", "Rafe", "Sunny", "Tove", "Idris", "Lena",
	"Marlo", "Esme", "Hugo", "Yuki", "Dara", "Bruno", "Pia", "Zeke"}

type trade struct {
	name, pattern, group string
	size                 int
	basket               float64 // usual sale; 0 for a business with no till
	sells                []item
	gives                string
	needs                []string
}

// trades by persona. Groups: food, home, wear, leisure, health, online, work.
var trades = map[string][]trade{
	"small-shop": {
		{"Café", "%s Coffee", "food", 1, 22, []item{{"Flat white", 5}, {"Toasted sandwich", 13}, {"Bag of beans", 19}}, "", []string{"bread", "fruit and veg"}},
		{"Bakery", "%s Bakehouse", "food", 1, 24, []item{{"Sourdough loaf", 9}, {"Half-dozen pastries", 24}, {"Celebration cake", 58}}, "bread", []string{"wholesale food"}},
		{"Greengrocer", "%s Greens", "food", 1, 34, []item{{"Veg box", 32}, {"Punnet of berries", 6}, {"Bag of oranges", 8}}, "fruit and veg", []string{"freight"}},
		{"Butcher", "%s & Daughters Butchers", "food", 1, 42, []item{{"Sausages, a dozen", 16}, {"Lamb shoulder", 38}, {"Weekend barbecue pack", 65}}, "", []string{"wholesale food"}},
		{"Bookshop", "%s Books", "leisure", 1, 38, []item{{"New paperback", 23}, {"Picture book", 19}, {"Second-hand hardback", 12}}, "", []string{"freight"}},
		{"Florist", "%s Flowers", "home", 1, 52, []item{{"Seasonal bunch", 35}, {"Potted fern", 28}, {"Wedding bouquet", 180}}, "", []string{"garden stock"}},
		{"Chemist", "%s Chemist", "health", 1, 28, []item{{"Prescription", 12}, {"Sunscreen", 18}, {"First-aid kit", 34}}, "", []string{"medicines"}},
		{"Record shop", "%s Records", "leisure", 1, 44, []item{{"New LP", 48}, {"Used LP", 18}, {"Record cleaning kit", 30}}, "", []string{"freight"}},
		{"Toy shop", "%s Toys", "leisure", 1, 40, []item{{"Wooden train", 36}, {"Board game", 55}, {"Kite", 24}}, "", []string{"freight"}},
		{"Pet shop", "%s Pets", "home", 1, 46, []item{{"Dog food, 10 kg", 62}, {"Cat toy", 9}, {"Aquarium plants", 15}}, "", []string{"wholesale food"}},
		{"Tailor", "%s Alterations", "wear", 1, 36, []item{{"Hem trousers", 25}, {"Replace a zip", 32}, {"Take in a jacket", 60}}, "", []string{"cloth"}},
		{"Hardware shop", "%s Hardware", "home", 1, 48, []item{{"Tin of paint", 58}, {"Box of screws", 9}, {"Claw hammer", 32}}, "", []string{"tools and timber"}},
	},
	"mid-retailer": {
		{"Outdoor shop", "%s Outdoors", "leisure", 2, 95, []item{{"Two-person tent", 280}, {"Walking boots", 190}, {"Head torch", 45}}, "", []string{"cloth", "freight"}},
		{"Department store", "%s & Co", "wear", 2, 75, []item{{"Linen shirt", 79}, {"Bath towels, pair", 48}, {"Saucepan", 65}}, "", []string{"cloth", "freight"}},
		{"Garden centre", "%s Nursery", "home", 2, 58, []item{{"Lemon tree", 55}, {"Potting mix", 14}, {"Terracotta pot", 32}}, "garden stock", []string{"freight"}},
		{"Supermarket", "%s Grocers", "food", 2, 64, []item{{"Weekly shop", 140}, {"Roast chicken", 14}, {"Milk, 2 L", 4}}, "wholesale food", []string{"fruit and veg", "freight"}},
		{"Electronics shop", "%s Electrical", "home", 2, 110, []item{{"Headphones", 149}, {"Kettle", 59}, {"Phone cable", 19}}, "", []string{"freight", "repairs"}},
		{"Timber yard", "%s Timber & Tools", "home", 2, 85, []item{{"Pine, 2.4 m", 12}, {"Cordless drill", 189}, {"Ladder", 160}}, "tools and timber", []string{"freight"}},
		{"Wine merchant", "%s Cellars", "food", 2, 70, []item{{"House red", 18}, {"Mixed dozen", 190}, {"Sparkling", 34}}, "", []string{"freight"}},
		{"Clothing chain", "%s Clothing", "wear", 2, 62, []item{{"Jeans", 89}, {"T-shirt", 29}, {"Raincoat", 130}}, "cloth", []string{"freight", "design"}},
	},
	"large-platform": {
		{"Online marketplace", "%s Market", "online", 3, 48, []item{{"Anything posted tomorrow", 30}, {"Seller listing", 5}, {"Annual delivery pass", 79}}, "", []string{"freight", "design"}},
		{"Ticket seller", "%s Tickets", "online", 3, 85, []item{{"Concert ticket", 95}, {"Football ticket", 42}, {"Theatre, pair", 130}}, "", []string{"design"}},
		{"Games store", "%s Games", "online", 3, 30, []item{{"New release", 69}, {"Indie game", 18}, {"Season pass", 15}}, "", []string{"software"}},
		{"Food delivery", "%s Eats", "online", 3, 38, []item{{"Dinner for two", 52}, {"Lunch delivery", 24}, {"Monthly pass", 12}}, "", []string{"software"}},
		{"Travel booking", "%s Travel", "online", 3, 110, []item{{"Hotel night", 165}, {"Airport transfer", 48}, {"Travel cover", 39}}, "", []string{"software"}},
	},
	"startup": {
		{"App studio", "%s Labs", "work", 1, 0, []item{{Name: "Mobile apps"}, {Name: "Prototypes"}}, "software", []string{"design"}},
		{"Design studio", "Studio %s", "work", 1, 0, []item{{Name: "Branding"}, {Name: "Packaging"}}, "design", []string{"print"}},
		{"Repair workshop", "%s Repairs", "work", 1, 0, []item{{Name: "Phone repairs"}, {Name: "Appliance repairs"}}, "repairs", []string{"freight"}},
		{"Print shop", "%s Press", "work", 1, 0, []item{{Name: "Posters"}, {Name: "Catalogues"}}, "print", []string{"freight"}},
		{"Drone surveyor", "%s Aerial", "work", 1, 0, []item{{Name: "Roof surveys"}, {Name: "Crop maps"}}, "surveys", []string{"software"}},
		{"Podcast company", "%s Audio", "work", 1, 0, []item{{Name: "Podcasts"}, {Name: "Audio adverts"}}, "", []string{"design"}},
		{"Solar installer", "%s Solar", "work", 1, 0, []item{{Name: "Roof panels"}, {Name: "Home batteries"}}, "", []string{"surveys"}},
	},
	"mid-market": {
		{"Haulage firm", "%s Haulage", "work", 2, 0, []item{{Name: "Pallet delivery"}, {Name: "Overnight freight"}}, "freight", []string{"software"}},
		{"Food wholesaler", "%s Provisions", "food", 2, 0, []item{{Name: "Flour and dry goods"}, {Name: "Chilled supply"}}, "wholesale food", []string{"freight"}},
		{"Architects", "%s Architects", "work", 2, 0, []item{{Name: "House plans"}, {Name: "Shop fit-outs"}}, "", []string{"surveys", "print"}},
		{"Law firm", "%s Legal", "work", 2, 0, []item{{Name: "Contracts"}, {Name: "Property law"}}, "", []string{"print"}},
		{"Insurance broker", "%s Cover", "work", 2, 0, []item{{Name: "Shop insurance"}, {Name: "Vehicle fleets"}}, "", []string{"surveys", "software"}},
		{"Textile mill", "%s Mills", "wear", 2, 0, []item{{Name: "Woven cloth"}, {Name: "Workwear"}}, "cloth", []string{"freight", "design"}},
	},
	"enterprise": {
		{"Shipping line", "%s Line", "work", 3, 0, []item{{Name: "Container freight"}, {Name: "Island ferries"}}, "freight", []string{"software"}},
		{"Medicines maker", "%s Pharma", "health", 3, 0, []item{{Name: "Prescription medicines"}, {Name: "Vaccines"}}, "medicines", []string{"freight"}},
		{"Energy company", "%s Energy", "work", 3, 0, []item{{Name: "Electricity"}, {Name: "Business gas"}}, "", []string{"surveys"}},
		{"Engineering group", "%s Engineering", "work", 3, 0, []item{{Name: "Bridges"}, {Name: "Water works"}}, "", []string{"surveys", "freight"}},
	},
}
