# Every screen on one page, and what changed

`proofstack gallery` puts a folder of pictures on one page. With an older folder it holds each picture against the old one, with Playwright's own picture check, so a reviewer sees what a change did to the product's screens and nothing else. The pictures here are of a made-up tea shop: between the two folders one button got another color, one screen is new and one is gone.

## Requirements

- **REQ-1** The gallery command shall put every PNG picture in a folder on one page, by the names, groups and labels in its pictures.json.
- **REQ-2** When it is given an older folder, the gallery command shall list the pictures that changed, that are new and that are gone, and no others.
- **REQ-3** When a picture changed, the page shall show it before and after, with what differs unless that is too little to mark, and then say so.
- **REQ-4** When both folders hold the same pictures, the gallery command shall report no change.
- **REQ-5** If the folder to write to holds something other than a gallery, then the gallery command shall refuse and leave it as it is.
- **REQ-6** When a reviewer picks a label, searches, or asks for the changed pictures, the page shall show only the pictures that fit.

## Scenarios

### SC-1 Compare two folders

Covers: REQ-1, REQ-2, REQ-3

- When I make a gallery of the new folder against the old one
- Then it counts one changed, one new and one gone, and names them
- And the page has a picture of what differs

### SC-2 The same pictures twice

Covers: REQ-4

- When I make a gallery of a folder against itself
- Then nothing changed

### SC-3 A folder with something else in it

Covers: REQ-5

- When I ask for the gallery in a folder that holds other files
- Then it refuses and says to name another folder
- And those files are still there

### SC-4 Find a picture on the page

Covers: REQ-1, REQ-6

- Given the gallery of the new folder against the old one
- When I ask for only the changed pictures
- Then three are left
- When I ask for phone pictures
- Then none fits, until I ask for all of them again
- When I search for words that one picture has
- Then only that one is left

### SC-5 Look at one change up close

Covers: REQ-3

- Given the gallery of the new folder against the old one
- When I open the changed picture
- Then I can switch between before, after and what differs
