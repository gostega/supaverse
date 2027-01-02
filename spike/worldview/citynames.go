package main

// The made-up half of the map: words for names, and what each kind of
// business sells, needs and supplies. Prices are in whole currency units.

var providerTrade = map[string]string{
	"gateway": "Payment gateway", "scheme": "Card scheme", "saas": "Online workspace",
	"supplier": "Sign-in service", "clinic": "Veterinary clinic",
}

// place is a real city, chosen to sit inside its nominal time zone band, so an
// island lands between the right pair of meridians. Only London changes its
// clocks; a world's offset never does.
type place struct {
	name     string
	lat, lon float64
}

var places = map[int]place{-5: {"Bogotá", 4.7, -74.1}, 0: {"London", 51.5, -0.1}, 1: {"Kinshasa", -4.3, 15.3}, 10: {"Brisbane", -27.5, 153}}

var streetNames = []string{"Lantern Street", "Cooper's Row", "Saltworks Road", "Plover Street", "Ropewalk", "Tern Street", "Mill Race", "Signal Street",
	"Orchard Row", "Foundry Road", "Chandler Street", "Heron Street", "Weir Road", "Almond Street", "Packhorse Lane", "Beacon Street"}

// People are named for their city: owners, and the businesses called after
// them. Common names, put together at random.
var surnames = map[int][]string{
	-5: {"Rojas", "Gómez", "Castillo", "Herrera", "Moreno", "Vargas", "Quintero", "Restrepo", "Cárdenas", "Ospina", "Salazar", "Pardo", "Mejía", "Rincón", "Acosta", "Beltrán"},
	0:  {"Hughes", "Patel", "Clarke", "Okafor", "Ahmed", "Barker", "Whitfield", "Shah", "Lennox", "Reid", "Kaur", "Osborne", "Fletcher", "Baptiste", "Moran", "Pryce"},
	1:  {"Mbuyi", "Kabongo", "Ilunga", "Tshibangu", "Mukendi", "Kalala", "Lukusa", "Ngoy", "Kasongo", "Mutamba", "Banza", "Lumbala", "Makiese", "Nzuzi", "Matondo", "Mabiala"},
	10: {"Nguyen", "Walker", "Sullivan", "Papadakis", "Chen", "Mitchell", "Rossi", "Campbell", "Singh", "Doyle", "Fraser", "Kowalski", "Tran", "Bennett", "O'Brien", "Marsh"},
}
var firstNames = map[int][]string{
	-5: {"Camila", "Andrés", "Valentina", "Santiago", "Lucía", "Julián", "Paola", "Mateo", "Daniela", "Felipe", "Mariana", "Óscar"},
	0:  {"Aisha", "Daniel", "Zoe", "Kwame", "Hannah", "Raj", "Fatima", "Oliver", "Grace", "Tunde", "Niamh", "Marcus"},
	1:  {"Grâce", "Patrick", "Chantal", "Dieudonné", "Espérance", "Junior", "Merveille", "Christelle", "Fiston", "Naomie", "Blaise", "Clarisse"},
	10: {"Emma", "Liam", "Mai", "Jack", "Priya", "Nikos", "Chloe", "Tom", "Wei", "Ruby", "Angus", "Leila"},
}

// tradeNames are what businesses of a trade call themselves. {s} is the
// owner's surname and {t} a partner's. The rest are used once each.
var tradeNames = map[string][]string{
	"Café":               {"{s}'s Coffee", "Two Sugars", "Early Bird Coffee House", "The Slow Pour", "Corner Cup Coffee"},
	"Bakery":             {"{s} Bakery", "{s} & Sons Bakery", "The Warm Loaf", "Crumbs on the Corner", "Daily Rise Bakery"},
	"Greengrocer":        {"{s}'s Fruit & Veg", "The Good Turnip", "Fresh Off the Truck", "Market Lane Greengrocer"},
	"Butcher":            {"{s} Family Butchers", "{s} & Son Quality Meats", "The Honest Butcher", "Chop & Change Butchers"},
	"Bookshop":           {"{s}'s Bookshop", "Just One More Page", "The Dog-Eared Page", "Rainy Day Books"},
	"Florist":            {"{s} Flowers", "The Happy Stem", "Petal & Pot", "Say It With Stems"},
	"Chemist":            {"{s} Pharmacy", "{s}'s Chemist", "High Street Family Pharmacy", "Good Day Chemist"},
	"Record shop":        {"{s}'s Records", "Side B Records", "Needle Drop Music", "Dusty Crates"},
	"Toy shop":           {"{s}'s Toys", "The Wonky Giraffe", "Rainy Afternoon Toys", "Box of Tricks Toys"},
	"Pet shop":           {"{s} Pet Supplies", "Wag & Purr", "The Muddy Paw", "Furry Friends Pet Shop"},
	"Tailor":             {"{s} Alterations", "{s} Tailoring", "A Stitch in Time Alterations", "Nip & Tuck Tailors"},
	"Hardware shop":      {"{s} Hardware", "{s} & Sons Hardware", "Nuts & Bolts Hardware", "The Handy Shop"},
	"Outdoor shop":       {"{s} Camping & Outdoors", "Muddy Boots Outdoors", "Wrong Turn Outfitters", "Campfire Supply Co"},
	"Department store":   {"{s}'s", "{s} & {t}", "{s} Brothers", "The Grand Parade Store"},
	"Garden centre":      {"{s} Garden Centre", "Green Thumb Garden Centre", "The Potting Shed", "Riverside Plants"},
	"Supermarket":        {"{s}'s Supermarket", "Basket & Co", "Family Fare Supermarket", "Value Trolley"},
	"Electronics shop":   {"{s} Electrical", "Bright Spark Electronics", "Plug & Socket", "GadgetBarn"},
	"Timber yard":        {"{s} Timber", "{s} & Sons Building Supplies", "Two by Four Timber", "Measure Twice Timber"},
	"Wine merchant":      {"{s} Wines", "{s} & {t} Wine Merchants", "The Last Cork", "Second Glass Wine Co"},
	"Clothing chain":     {"{s} Menswear", "Monday Clothing", "Odd Socks Clothing", "Plain & Simple"},
	"Online marketplace": {"Everything Shed", "ParcelPony", "BidBucket", "Cartwheel Market"},
	"Ticket seller":      {"Row Twelve", "TicketOtter", "Front Row Fox"},
	"Games store":        {"Couch Goblin", "Pixel Badger", "Second Player Games"},
	"Food delivery":      {"Noodle Taxi", "ForkRocket", "Hungry Pelican"},
	"Travel booking":     {"Far Pillow", "Suitcase Sam", "WindowSeat Travel"},
	"App studio":         {"{s} Software", "Big Button Apps", "Tap Twice", "Shipped by Friday", "Small Screen Studio"},
	"Design studio":      {"{s} Design", "Studio {s}", "Make It Bigger", "Third Draft Studio"},
	"Repair workshop":    {"{s} Repairs", "Cracked Screen Clinic", "FixIt Fast", "Good as New Repairs"},
	"Print shop":         {"{s} Printing", "Ink & Paper Printers", "Same Day Print", "CopyCat Printing"},
	"Drone surveyor":     {"{s} Surveys", "Bird's Eye Surveys", "RoofCheck Drones", "High Hover"},
	"Podcast company":    {"{s} Media", "Hot Mic Studios", "Talking Heads Up", "Quiet on Set Audio"},
	"Solar installer":    {"{s} Solar", "Sunny Side Up Solar", "Bright Roof Solar", "Switch to Sun"},
	"Haulage firm":       {"{s} Transport", "{s} & Sons Haulage", "Long Road Logistics", "Full Load Freight"},
	"Food wholesaler":    {"{s} Foods", "{s} Wholesale", "Big Pantry Wholesale", "Kitchen Door Foods"},
	"Architects":         {"{s} {t} Architects", "{s} & Partners", "Straight Line Architects"},
	"Law firm":           {"{s} & {t}", "{s}, {t} & Associates", "{s} Legal"},
	"Insurance broker":   {"{s} Insurance Brokers", "{s} & {t} Insurance", "Just in Case Insurance"},
	"Textile mill":       {"{s} Textiles", "{s} Fabrics", "Warp & Weft Fabrics"},
	"Shipping line":      {"{s} Shipping", "{s} Maritime", "Long Wake Lines"},
	"Medicines maker":    {"{s} Pharmaceuticals", "{s} Laboratories", "Spoonful Health"},
	"Energy company":     {"{s} Energy", "Lights On Energy", "Common Current"},
	"Engineering group":  {"{s} Engineering", "{s} {t} Group", "Load Bearing Engineering"},
}

type trade struct {
	name, group string
	size        int
	basket      float64 // usual sale; 0 for a business with no till
	sells       []item
	gives       string
	needs       []string
}

// trades by persona. Groups: food, home, wear, leisure, health, online, work.
var trades = map[string][]trade{
	"small-shop": {
		{"Café", "food", 1, 22, []item{{"Flat white", 5}, {"Toasted sandwich", 13}, {"Bag of beans", 19}}, "", []string{"bread", "fruit and veg"}},
		{"Bakery", "food", 1, 24, []item{{"Sourdough loaf", 9}, {"Half-dozen pastries", 24}, {"Celebration cake", 58}}, "bread", []string{"wholesale food"}},
		{"Greengrocer", "food", 1, 34, []item{{"Veg box", 32}, {"Punnet of berries", 6}, {"Bag of oranges", 8}}, "fruit and veg", []string{"freight"}},
		{"Butcher", "food", 1, 42, []item{{"Sausages, a dozen", 16}, {"Lamb shoulder", 38}, {"Weekend barbecue pack", 65}}, "", []string{"wholesale food"}},
		{"Bookshop", "leisure", 1, 38, []item{{"New paperback", 23}, {"Picture book", 19}, {"Second-hand hardback", 12}}, "", []string{"freight"}},
		{"Florist", "home", 1, 52, []item{{"Seasonal bunch", 35}, {"Potted fern", 28}, {"Wedding bouquet", 180}}, "", []string{"garden stock"}},
		{"Chemist", "health", 1, 28, []item{{"Prescription", 12}, {"Sunscreen", 18}, {"First-aid kit", 34}}, "", []string{"medicines"}},
		{"Record shop", "leisure", 1, 44, []item{{"New LP", 48}, {"Used LP", 18}, {"Record cleaning kit", 30}}, "", []string{"freight"}},
		{"Toy shop", "leisure", 1, 40, []item{{"Wooden train", 36}, {"Board game", 55}, {"Kite", 24}}, "", []string{"freight"}},
		{"Pet shop", "home", 1, 46, []item{{"Dog food, 10 kg", 62}, {"Cat toy", 9}, {"Aquarium plants", 15}}, "", []string{"wholesale food"}},
		{"Tailor", "wear", 1, 36, []item{{"Hem trousers", 25}, {"Replace a zip", 32}, {"Take in a jacket", 60}}, "", []string{"cloth"}},
		{"Hardware shop", "home", 1, 48, []item{{"Tin of paint", 58}, {"Box of screws", 9}, {"Claw hammer", 32}}, "", []string{"tools and timber"}},
	},
	"mid-retailer": {
		{"Outdoor shop", "leisure", 2, 95, []item{{"Two-person tent", 280}, {"Walking boots", 190}, {"Head torch", 45}}, "", []string{"cloth", "freight"}},
		{"Department store", "wear", 2, 75, []item{{"Linen shirt", 79}, {"Bath towels, pair", 48}, {"Saucepan", 65}}, "", []string{"cloth", "freight"}},
		{"Garden centre", "home", 2, 58, []item{{"Lemon tree", 55}, {"Potting mix", 14}, {"Terracotta pot", 32}}, "garden stock", []string{"freight"}},
		{"Supermarket", "food", 2, 64, []item{{"Weekly shop", 140}, {"Roast chicken", 14}, {"Milk, 2 L", 4}}, "wholesale food", []string{"fruit and veg", "freight"}},
		{"Electronics shop", "home", 2, 110, []item{{"Headphones", 149}, {"Kettle", 59}, {"Phone cable", 19}}, "", []string{"freight", "repairs"}},
		{"Timber yard", "home", 2, 85, []item{{"Pine, 2.4 m", 12}, {"Cordless drill", 189}, {"Ladder", 160}}, "tools and timber", []string{"freight"}},
		{"Wine merchant", "food", 2, 70, []item{{"House red", 18}, {"Mixed dozen", 190}, {"Sparkling", 34}}, "", []string{"freight"}},
		{"Clothing chain", "wear", 2, 62, []item{{"Jeans", 89}, {"T-shirt", 29}, {"Raincoat", 130}}, "cloth", []string{"freight", "design"}},
	},
	"large-platform": {
		{"Online marketplace", "online", 3, 48, []item{{"Anything posted tomorrow", 30}, {"Seller listing", 5}, {"Annual delivery pass", 79}}, "", []string{"freight", "design"}},
		{"Ticket seller", "online", 3, 85, []item{{"Concert ticket", 95}, {"Football ticket", 42}, {"Theatre, pair", 130}}, "", []string{"design"}},
		{"Games store", "online", 3, 30, []item{{"New release", 69}, {"Indie game", 18}, {"Season pass", 15}}, "", []string{"software"}},
		{"Food delivery", "online", 3, 38, []item{{"Dinner for two", 52}, {"Lunch delivery", 24}, {"Monthly pass", 12}}, "", []string{"software"}},
		{"Travel booking", "online", 3, 110, []item{{"Hotel night", 165}, {"Airport transfer", 48}, {"Travel cover", 39}}, "", []string{"software"}},
	},
	"startup": {
		{"App studio", "work", 1, 0, []item{{Name: "Mobile apps"}, {Name: "Prototypes"}}, "software", []string{"design"}},
		{"Design studio", "work", 1, 0, []item{{Name: "Branding"}, {Name: "Packaging"}}, "design", []string{"print"}},
		{"Repair workshop", "work", 1, 0, []item{{Name: "Phone repairs"}, {Name: "Appliance repairs"}}, "repairs", []string{"freight"}},
		{"Print shop", "work", 1, 0, []item{{Name: "Posters"}, {Name: "Catalogues"}}, "print", []string{"freight"}},
		{"Drone surveyor", "work", 1, 0, []item{{Name: "Roof surveys"}, {Name: "Crop maps"}}, "surveys", []string{"software"}},
		{"Podcast company", "work", 1, 0, []item{{Name: "Podcasts"}, {Name: "Audio adverts"}}, "", []string{"design"}},
		{"Solar installer", "work", 1, 0, []item{{Name: "Roof panels"}, {Name: "Home batteries"}}, "", []string{"surveys"}},
	},
	"mid-market": {
		{"Haulage firm", "work", 2, 0, []item{{Name: "Pallet delivery"}, {Name: "Overnight freight"}}, "freight", []string{"software"}},
		{"Food wholesaler", "food", 2, 0, []item{{Name: "Flour and dry goods"}, {Name: "Chilled supply"}}, "wholesale food", []string{"freight"}},
		{"Architects", "work", 2, 0, []item{{Name: "House plans"}, {Name: "Shop fit-outs"}}, "", []string{"surveys", "print"}},
		{"Law firm", "work", 2, 0, []item{{Name: "Contracts"}, {Name: "Property law"}}, "", []string{"print"}},
		{"Insurance broker", "work", 2, 0, []item{{Name: "Shop insurance"}, {Name: "Vehicle fleets"}}, "", []string{"surveys", "software"}},
		{"Textile mill", "wear", 2, 0, []item{{Name: "Woven cloth"}, {Name: "Workwear"}}, "cloth", []string{"freight", "design"}},
	},
	"enterprise": {
		{"Shipping line", "work", 3, 0, []item{{Name: "Container freight"}, {Name: "Island ferries"}}, "freight", []string{"software"}},
		{"Medicines maker", "health", 3, 0, []item{{Name: "Prescription medicines"}, {Name: "Vaccines"}}, "medicines", []string{"freight"}},
		{"Energy company", "work", 3, 0, []item{{Name: "Electricity"}, {Name: "Business gas"}}, "", []string{"surveys"}},
		{"Engineering group", "work", 3, 0, []item{{Name: "Bridges"}, {Name: "Water works"}}, "", []string{"surveys", "freight"}},
	},
}
