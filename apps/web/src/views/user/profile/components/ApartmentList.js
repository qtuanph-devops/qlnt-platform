import { Box, Text, VStack, HStack, IconButton, useColorModeValue } from "@chakra-ui/react";
import { MdPeople, MdInfo, MdReceipt } from "react-icons/md";
import Card from "components/card/Card.js";
import { useEffect, useState } from "react";
import UserListModal from './UserListModal';
import BillListModal from './BillListModal';
import AppartmentModal from "./ApartmentDetailModal";
const API_BASE_URL = process.env.REACT_APP_API_BASE_URL;
const ApartmentList = ({ apartmentNumbers: apartmentNumbersProp, managed = false, ...rest }) => {
  const [apartmentNumbers, setApartmentNumbers] = useState(apartmentNumbersProp || []);
  const [detailCache, setDetailCache] = useState({});
  const [residents, setResidents] = useState([]);
  const [isUserListOpen, setUserListOpen] = useState(false);

  const [bills, setBills] = useState([]);
  const [isBillsListOpen, setBillsListOpen] = useState(false);

  const [details, setDetails] = useState({
    apartmentNumber: '',
    roomNumber: '',
    floor: '',
    area: '',
    status: '',
    type: '',
  });
  const [isApartmentOpen, setApartmentOpen] = useState(false);

  useEffect(() => {
    if (managed) {
      setApartmentNumbers(Array.isArray(apartmentNumbersProp) ? apartmentNumbersProp : []);
      return;
    }
    if (Array.isArray(apartmentNumbersProp)) {
      setApartmentNumbers(apartmentNumbersProp);
      return;
    }
    const fetchUserData = async () => {
      try {
        const token = localStorage.getItem("token");
        const response = await fetch(`${API_BASE_URL}/api/user/home`, {
          method: "GET",
          headers: {
            "Authorization": `Bearer ${token}`,
            "Content-Type": "application/json"
          }
        });
        const rawData = await response.json();
        setApartmentNumbers(rawData.resident?.apartmentNumbers || []);
      } catch (error) {
        console.error("Error fetching user data:", error);
      }
    };

    fetchUserData();
  }, [apartmentNumbersProp, managed]);

  const loadApartmentDetail = async (apartmentNumber) => {
    if (detailCache[apartmentNumber]) {
      return detailCache[apartmentNumber];
    }
    const token = localStorage.getItem("token");
    const response = await fetch(`${API_BASE_URL}/api/user/apartment-detail?apartmentNumber=${encodeURIComponent(apartmentNumber)}`, {
      method: "GET",
      headers: {
        "Authorization": `Bearer ${token}`,
        "Content-Type": "application/json"
      }
    });
    const data = await response.json();
    setDetailCache((prev) => ({ ...prev, [apartmentNumber]: data }));
    return data;
  };

  const handleViewResidents = async (apartmentNumber) => {
    try {
      const data = await loadApartmentDetail(apartmentNumber);
      setResidents(data.residents || []);
      setUserListOpen(true);
    } catch (error) {
      console.error("Error fetching residents:", error);
    }
  };

  const handleViewApartment = async (apartmentNumber) => {
    try {
      const data = await loadApartmentDetail(apartmentNumber);
      setDetails(data.apartment || {});
      setApartmentOpen(true);
    } catch (error) {
      console.error("Error fetching apartment detail:", error);
    }
  };

  const handleViewBill = async (apartmentNumber) => {
    try {
      const data = await loadApartmentDetail(apartmentNumber);
      setBills(data.bills || []);
      setBillsListOpen(true);
    } catch (error) {
      console.error("Error fetching bills:", error);
    }
  };

  const textColorPrimary = useColorModeValue("secondaryGray.900", "white");
  const textColorSecondary = "gray.400";
  const bgColor = useColorModeValue("gray.100", "gray.700");

  return (
    <Card mb={{ base: "0px", "2xl": "20px" }} {...rest}>
      <Text
        color={textColorPrimary}
        fontWeight="bold"
        fontSize="2xl"
        mt="10px"
        mb="4px"
      >
        Your Apartments
      </Text>
      <VStack align="start" spacing={3} width="full">
        {apartmentNumbers.length === 0 ? (
          <Text color={textColorSecondary} fontSize="sm">
            No apartments assigned.
          </Text>
        ) : apartmentNumbers.map((number, index) => (
          <Box
            key={index}
            display="flex"
            alignItems="center"
            justifyContent="space-between"
            width="full"
            p={3}
            borderRadius="md"
            bg={bgColor}
          >
            <Text color={textColorPrimary} fontSize="md" fontWeight="medium">
              Apartment: {number}
            </Text>
            <HStack spacing={2}>
              <IconButton
                aria-label="View Residents"
                icon={<MdPeople />}
                size="sm"
                colorScheme="blue"
                onClick={() => handleViewResidents(number)}
              />
              <IconButton
                aria-label="View Details"
                icon={<MdInfo />}
                size="sm"
                colorScheme="green"
                onClick={() => handleViewApartment(number)}
              />
              <IconButton
                aria-label="View Bills"
                icon={<MdReceipt />}
                size="sm"
                colorScheme="red"
                onClick={() => handleViewBill(number)}
              />
            </HStack>
          </Box>
        ))}
      </VStack>
            <UserListModal
              isOpen={isUserListOpen}
              onClose={() => setUserListOpen(false)}
              users={residents}
            />
            <BillListModal
              isOpen={isBillsListOpen}
              onClose={() => setBillsListOpen(false)}
              users={bills}
            />
            <AppartmentModal
              isOpen={isApartmentOpen}
              onClose={() => setApartmentOpen(false)}
              userData={details?.apartmentNumber ? details : { apartmentNumber: '', roomNumber: '', floor: '', area: '', dateCreated: '' }}
            />
    </Card>
  );
};

export default ApartmentList;
